package domain

import (
	"strings"
	"time"

	"odea/shared/apiv3"
)

// Detail never holds a credential nor a provider's raw answer.
type MachineAccountAccess struct {
	MachineID           int64
	ToolAccountID       int64
	State               AccessState
	ReasonCode          AccessReasonCode
	Source              AccessSource
	LocalConflict       bool
	LocalConflictSource AccessSource
	Detail              string
	CheckedAt           time.Time
}

func CredentialFailure(state CredentialState) (failure AccessState, reason AccessReasonCode, ok bool) {
	switch state {
	case CredentialStateAbsent:
		return AccessStateMissing, AccessReasonCredentialMissing, true
	case CredentialStateRevokedByProvider:
		return AccessStateRefused, AccessReasonKeyRefusedByProvider, true
	case CredentialStateExhausted:
		return AccessStateExhausted, AccessReasonCreditExhausted, true
	default:
		return "", "", false
	}
}

// Odea answers for the credentials it manages, the machine's connector for the others.
func EffectiveMachineAccountAccess(facts MachineAccessFacts) MachineAccountAccess {
	acc := WithSubscriptionAccess(facts.Account)
	access := MachineAccountAccess{ToolAccountID: acc.ID, Source: externalAccessSource(acc)}
	if facts.Observed != nil {
		access = *facts.Observed
	}
	judged := func(state AccessState, reason AccessReasonCode) MachineAccountAccess {
		access.State, access.ReasonCode = state, reason
		return access
	}
	if acc.CredentialCustody == CredentialCustodyOdeaManaged {
		access.Source = AccessSourceOdeaSecret
		if state, reason, failed := CredentialFailure(acc.CredentialState); failed {
			return judged(state, reason)
		}
	}
	switch {
	case !facts.MachineAllowed:
		return judged(AccessStateMissing, AccessReasonMachineNotAllowed)
	case !facts.MachineOnline:
		return judged(AccessStateOffline, AccessReasonMachineOffline)
	case acc.CredentialCustody == CredentialCustodyOdeaManaged:
		if !anyToolInjects(facts.Installations, acc) {
			return judged(AccessStateMissing, AccessReasonNoInjectableTool)
		}
		if access.LocalConflict {
			return judged(AccessStateRefused, AccessReasonLocalCredentialConflict)
		}
		return judged(AccessStateReady, "")
	case acc.AccessMode == AccessModeLocal:
		return judged(localEndpointAccess(facts.Installations, acc.ID))
	case facts.Observed != nil:
		return access
	case anyInstallationBinds(facts.Installations, acc.ID):
		return judged(AccessStateReady, "")
	default:
		return judged(AccessStateUnknown, "")
	}
}

// A quota reading that failed does not prove that a login is lost.
func ObservedMachineAccountAccess(acc ToolAccount, readCode apiv3.QuotaReadCode, checkedAt time.Time) MachineAccountAccess {
	acc = WithSubscriptionAccess(acc)
	access := MachineAccountAccess{
		ToolAccountID: acc.ID,
		State:         AccessStateReady,
		Source:        externalAccessSource(acc),
		CheckedAt:     checkedAt,
	}
	keyed := acc.AccessMode == AccessModeAPIKey
	switch {
	case readCode == apiv3.QuotaReadAuthFailed && keyed:
		access.State, access.ReasonCode = AccessStateRefused, AccessReasonKeyRefusedByProvider
	case readCode == apiv3.QuotaReadRateLimited && keyed:
		access.State, access.ReasonCode = AccessStateExhausted, AccessReasonCreditExhausted
	case readCode == apiv3.QuotaReadAuthFailed && acc.AccessMode == AccessModeLogin:
		access.State, access.ReasonCode = AccessStateUnknown, AccessReasonProbeTransientError
	}
	if access.State != AccessStateReady {
		access.Detail = "quota reading: " + string(readCode)
	}
	return access
}

func externalAccessSource(acc ToolAccount) AccessSource {
	switch {
	case acc.AccessMode == AccessModeLocal:
		return AccessSourceLocalEndpoint
	case acc.AccessMode == AccessModeKeyless:
		return AccessSourceKeyless
	case strings.EqualFold(strings.TrimSpace(acc.Type), AccountTypeAPI):
		return AccessSourceKeyFile
	default:
		return AccessSourceToolCredentials
	}
}

func localEndpointAccess(installations []Installation, accountID int64) (AccessState, AccessReasonCode) {
	state, reason := AccessStateUnknown, AccessReasonCode("")
	for _, inst := range installations {
		for _, link := range inst.Accounts {
			if link.ToolAccountID != accountID || link.Available == nil {
				continue
			}
			ready, why := LocalAccountHasCapacity(link, 0)
			switch {
			case ready:
				return AccessStateReady, ""
			case why == "local_unavailable":
				state, reason = AccessStateOffline, AccessReasonLocalEndpointOffline
			default:
				state, reason = AccessStateExhausted, AccessReasonLocalSlotsFull
			}
		}
	}
	return state, reason
}

func anyInstallationBinds(installations []Installation, accountID int64) bool {
	for _, inst := range installations {
		if InstallationBindsAccount(inst, accountID) {
			return true
		}
	}
	return false
}

func anyToolInjects(installations []Installation, acc ToolAccount) bool {
	for _, inst := range installations {
		if takes, _ := installationTakesAccount(inst, acc); takes {
			return true
		}
	}
	return false
}
