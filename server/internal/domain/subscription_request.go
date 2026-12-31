package domain

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
	"odea/shared/keyfingerprint"
)

const (
	CredentialEntrustmentAnswerTTL  = 24 * time.Hour
	CredentialEntrustmentArrivalTTL = 5 * time.Minute
)

type SubscriptionRequest struct {
	ID                 int64
	OwnerUserID        int64
	ToolAccountID      int64
	MachineID          int64
	AccountKey         string
	StopsTools         []string
	RequesterSessionID *int64
	ThreadID           *int64
	ActionID           *int64
	State              apiv3.CredentialEntrustmentState
	Failure            apiv3.CredentialEntrustmentFailure
	CreatedAt          time.Time
	ExpiresAt          time.Time
	ClosedAt           *time.Time
	AnsweredBy         *int64
	Change             apiv3.SubscriptionSetting
	ValueBefore        string
	ValueAsked         string
	MessageID          *int64
}

func CheckKeyEntrustable(account ToolAccount, ownerID int64, machine MachineLastSeen, machines []MachineSnapshot) (identity string, stops []string, ref *Refusal) {
	acc := WithSubscriptionAccess(account)
	var choices []InventoryChoice
	for _, snapshot := range machines {
		if snapshot.ID == machine.ID {
			choices = snapshot.Choices
		}
	}
	switch {
	case acc.ID <= 0 || acc.OwnerUserID != ownerID || acc.EndedAt != nil:
		return "", nil, ExplicitAccountNotFoundRefusal(acc.ID)
	case acc.AccessMode != AccessModeAPIKey:
		return "", nil, entrustRefusal(acc, "it is not reached with an API key", "Choose an API-key subscription.")
	case acc.CredentialCustody != CredentialCustodyExternalTool:
		return "", nil, entrustRefusal(acc, "no tool keeps a key for it", "Nothing to hand over: see Subscriptions.")
	case !keyfingerprint.Known(acc.Provider):
		return "", nil, entrustRefusal(acc, "Odea cannot check a key of this provider", "Paste the key in Subscriptions.")
	}
	declaration := ReadCapabilities(acc.Capabilities).Machines[machine.Name]
	declared, _ := ReadAccountMachine(declaration)
	if !machineSendsKey(acc, declaration, choices) {
		return "", nil, entrustRefusal(acc, fmt.Sprintf("machine %q cannot send its key", machine.Name),
			"Choose a machine that holds this key, with an up-to-date connector.")
	}
	if !accountReceivedSomewhere(acc, machines) {
		return "", nil, entrustRefusal(acc, "no tool can receive its key from Odea", "Leave the key with the tool.")
	}
	return declared.Key, KeyEntrustStops(acc, ReadCapabilities(acc.Capabilities).Machines, machines), nil
}

func machineSendsKey(acc ToolAccount, declaration []byte, choices []InventoryChoice) bool {
	declared, _ := ReadAccountMachine(declaration)
	return declared.EntrustsKey && declared.Key != "" && MachineAllowedForAccount(acc, declaration, choices)
}

func KeyEntrustMachines(acc ToolAccount, declared map[string]json.RawMessage, machines []MachineSnapshot) []string {
	acc = WithSubscriptionAccess(acc)
	if acc.AccessMode != AccessModeAPIKey || acc.CredentialCustody != CredentialCustodyExternalTool ||
		!keyfingerprint.Known(acc.Provider) || !accountReceivedSomewhere(acc, machines) {
		return nil
	}
	var names []string
	for _, machine := range machines {
		if machineSendsKey(acc, declared[machine.Name], machine.Choices) {
			names = append(names, machine.Name)
		}
	}
	slices.Sort(names)
	return names
}

func accountReceivedSomewhere(acc ToolAccount, machines []MachineSnapshot) bool {
	kept := acc
	kept.CredentialCustody = CredentialCustodyOdeaManaged
	for _, machine := range machines {
		for _, inst := range machine.Installations {
			if takes, _ := installationTakesAccount(inst, kept); takes {
				return true
			}
		}
	}
	return false
}

func entrustRefusal(acc ToolAccount, cause, whatToDo string) *Refusal {
	return Conflict(apiv3.CodeInvalidAccount,
		fmt.Sprintf("The key of subscription %q (%s) cannot be entrusted: %s.", acc.Label, acc.Provider, cause), whatToDo)
}

func CheckEntrustmentMachineOnline(machine MachineLastSeen, now time.Time) *Refusal {
	if IsMachineOnline(MachineLiveness{ConnectorSeenAt: machine.SeenAt}, now, MachineConnectorWindow, MachineSessionWindow) {
		return nil
	}
	return Conflict(apiv3.CodeInvalidAccount,
		fmt.Sprintf("Machine %q is offline: it cannot send its key now.", machine.Name),
		"Start the machine, then answer again. Nothing was stored.")
}

func CheckEntrustmentAnswerer(actor Actor) *Refusal {
	if actor.Kind != ActorOperator || actor.UserID <= 0 {
		return Forbidden(apiv3.CodeUIOnly,
			"Only the owner can answer this, by clicking in the web interface.",
			"Nothing changed. The owner finds the card in For You.")
	}
	return nil
}

func CheckEntrustmentAsker(actor Actor) *Refusal {
	if actor.Kind != ActorSession || actor.SessionID <= 0 || actor.UserID <= 0 {
		return Forbidden(apiv3.CodeSessionRequired,
			"Only a session can ask this; the owner answers it.",
			"Use the Subscriptions screen to do it yourself.")
	}
	return nil
}

func CheckEntrustmentAnswer(request SubscriptionRequest, now time.Time) *Refusal {
	if request.State != apiv3.CredentialEntrustmentPending {
		return Conflict(apiv3.CodeAlreadyResolved,
			fmt.Sprintf("This request is already %s.", request.State),
			"Nothing to answer: reload For You.")
	}
	if !request.ExpiresAt.After(now) {
		return NewRefusal(410, apiv3.CodeExpired,
			"This request expired before your answer.",
			"Nothing was stored. Ask again if it is still wanted.")
	}
	return nil
}

func CheckEntrustmentStops(shown, now []string) *Refusal {
	if slices.Equal(shown, now) {
		return nil
	}
	return Conflict(apiv3.CodeInvalidAccount,
		"The tools that would stop changed since this request was shown.",
		"Reload For You, read the card again, then answer.")
}

func CheckEntrustedKeyArrival(request SubscriptionRequest, action Action, actor Actor, now time.Time) *Refusal {
	refuse := func(why string) *Refusal {
		return Conflict(apiv3.CodeAccountCredentialUnavailable,
			"This key is not expected: "+why+".", "Nothing was stored. Ask again if it is still wanted.")
	}
	switch {
	case actor.Kind != ActorMachine || actor.MachineID <= 0 || actor.MachineID != request.MachineID || actor.UserID != request.OwnerUserID:
		return Forbidden(apiv3.CodeForeignSession, "This action is not addressed to this machine.", "Authenticate with the target machine token.")
	case action.Type != apiv3.ActionAccountCredentialEntrust || action.State != ActionStateInProgress ||
		request.ActionID == nil || *request.ActionID != action.ID:
		return refuse("its action is not open")
	case request.State != apiv3.CredentialEntrustmentApproved || request.AnsweredBy == nil:
		return refuse("no open approval covers it")
	case !request.ExpiresAt.After(now):
		return refuse("the approval expired")
	}
	return nil
}

func CheckEntrustedKeyIdentity(provider, expected string, key APIKey) *Refusal {
	identity, ok := keyfingerprint.Identity(strings.ToLower(strings.TrimSpace(provider)), key.Reveal())
	if ok && identity == expected {
		return nil
	}
	return Conflict(apiv3.CodeAccountCredentialUnavailable,
		"fingerprint_mismatch: the key received is not the one declared for this subscription.",
		"Nothing was stored. Check which key the machine holds.")
}

func EntrustmentLine(request SubscriptionRequest, label, machine string) string {
	if !request.AsksKey() {
		return settingLine(request, label)
	}
	subject := fmt.Sprintf("Key of %s on %s", inertText(label), inertText(machine))
	switch request.State {
	case apiv3.CredentialEntrustmentPending:
		return subject + ": Odea asks its owner to entrust it to Odea for all their machines. The card is in For You; nothing happens before the answer."
	case apiv3.CredentialEntrustmentApproved:
		return subject + ": accepted by the owner, waiting for the machine to send it."
	case apiv3.CredentialEntrustmentDone:
		return subject + ": Odea keeps it now. The provider's answer follows."
	case apiv3.CredentialEntrustmentRefused:
		return subject + ": refused by the owner. Nothing was stored."
	case apiv3.CredentialEntrustmentExpired:
		return subject + ": expired before the key arrived or an answer was given. Nothing was stored."
	default:
		return subject + ": nothing was stored. " + entrustmentFailureReason(request.Failure)
	}
}

func entrustmentFailureReason(failure apiv3.CredentialEntrustmentFailure) string {
	switch failure {
	case apiv3.CredentialEntrustmentFingerprintMismatch:
		return "fingerprint_mismatch: the key on the machine is not the declared one."
	case apiv3.CredentialEntrustmentKeyUnreadable:
		return "The key is unreadable on the machine."
	case apiv3.CredentialEntrustmentInsecureAddress:
		return "The connector reaches Odea over plain HTTP at an address that is not this machine itself: switch it to HTTPS."
	case apiv3.CredentialEntrustmentSubscriptionChanged:
		return "The subscription or the machine changed since the request."
	default:
		return "The connector could not send it."
	}
}

func EntrustmentProviderLine(label string, state CredentialState) string {
	answer := "the provider accepts it"
	switch state {
	case CredentialStateRevokedByProvider:
		answer = "the provider refuses it: replace the key in Subscriptions"
	case CredentialStateExhausted:
		answer = "the provider says it has no credit left"
	}
	return fmt.Sprintf("Key of %s: %s.", inertText(label), answer)
}

func inertText(name string) string {
	clean := strings.Map(func(r rune) rune {
		if r == '`' || r < ' ' {
			return -1
		}
		return r
	}, name)
	return "`" + clean + "`"
}
