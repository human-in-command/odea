package domain

import (
	"encoding/json"
	"fmt"
	"time"

	"odea/shared/apiv3"
)

type LaunchConsent = apiv3.LaunchConsent

func InstallationLaunchConsent(inst Installation) *apiv3.LaunchConsent {
	if inst.LaunchConsent != nil {
		return inst.LaunchConsent.Normalized()
	}
	return ReadCapabilities(inst.Capabilities).LaunchConsent.Normalized()
}

// An absent or unreadable declaration does not wait.
func InstallationAwaitsConsent(inst Installation) bool {
	consent := InstallationLaunchConsent(inst)
	return consent != nil && consent.State == apiv3.LaunchConsentRequired
}

func WithoutInstallationsAwaitingConsent(installations []Installation) []Installation {
	out := make([]Installation, 0, len(installations))
	for _, inst := range installations {
		if !InstallationAwaitsConsent(inst) {
			out = append(out, inst)
		}
	}
	return out
}

// Only the human owner can give the consent, from the Machines view.
func ConsentRequiredRefusal(actorKind ActorKind, machine, tool string) *Refusal {
	why := fmt.Sprintf("Tool %q on machine %q waits for the consent of the machine's owner before it can be launched.", tool, machine)
	var ref *Refusal
	if actorKind == ActorSession {
		ref = Forbidden(apiv3.CodeToolConsentRequired, why,
			"Only the human owner can give it, on the Machines page. Launch again once it is given.")
	} else {
		ref = Conflict(apiv3.CodeToolConsentRequired, why,
			"Give it on the Machines page, then launch again.")
	}
	return ref.WithLaunchDetails(apiv3.LaunchRefusalDetails{
		ReasonCode: new(string(apiv3.CodeToolConsentRequired)),
		Tool:       new(tool),
		Machine:    new(machine),
	})
}

// Types that only one dedicated writer may create are refused on every generic path.
func CheckGenericActionType(actionType string) error {
	if actionType == apiv3.ActionLaunchConsentGive {
		return fmt.Errorf("action type %q can only be created by the owner's consent: %w", actionType, ErrForbidden)
	}
	if actionType == ActionTypeHostToolUpdate {
		return fmt.Errorf("action type %q can only be created by the owner's request: %w", actionType, ErrForbidden)
	}
	return nil
}

// A done action stays pending until a declaration measured after it.
// Returns nil when the owner may simply give consent again.
func LaunchConsentRequestOf(actionID int64, state string, finishedAt, measuredAt *time.Time, result []byte) *apiv3.LaunchConsentRequest {
	request := &apiv3.LaunchConsentRequest{ActionID: actionID, State: apiv3.LaunchConsentRequestPending}
	switch state {
	case ActionStateRequested, ActionStateInProgress:
	case ActionStateDone:
		if finishedAt != nil && measuredAt != nil && measuredAt.After(*finishedAt) {
			return nil
		}
	case ActionStateFailed, ActionStateRejected:
		var said struct {
			Detail string `json:"detail"`
			Error  string `json:"error"`
		}
		// An unreadable result leaves the failure without a reason.
		_ = json.Unmarshal(result, &said)
		request.State = apiv3.LaunchConsentRequestFailed
		request.Reason = said.Detail
		if request.Reason == "" {
			request.Reason = said.Error
		}
	default:
		return nil
	}
	return request
}
