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

// InstallationAwaitsConsent reports whether the tool would refuse to be launched
// until the owner of the machine consents (apiv3.LaunchConsent). An absent or
// unreadable declaration does not wait.
func InstallationAwaitsConsent(inst Installation) bool {
	consent := InstallationLaunchConsent(inst)
	return consent != nil && consent.State == apiv3.LaunchConsentRequired
}

// WithoutInstallationsAwaitingConsent keeps the installations an automatic pick
// may choose.
func WithoutInstallationsAwaitingConsent(installations []Installation) []Installation {
	out := make([]Installation, 0, len(installations))
	for _, inst := range installations {
		if !InstallationAwaitsConsent(inst) {
			out = append(out, inst)
		}
	}
	return out
}

// ConsentRequiredRefusal refuses a launch on a tool that waits for consent. Only
// the human owner can give it, from the Machines view.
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

// CheckGenericActionType refuses, on every path that writes an action of a type
// given by its caller, the types that only one dedicated writer may create.
func CheckGenericActionType(actionType string) error {
	if actionType == apiv3.ActionLaunchConsentGive {
		return fmt.Errorf("action type %q can only be created by the owner's consent: %w", actionType, ErrForbidden)
	}
	if actionType == ActionTypeHostToolUpdate {
		return fmt.Errorf("action type %q can only be created by the owner's request: %w", actionType, ErrForbidden)
	}
	return nil
}

// LaunchConsentRequestOf reads what became of the last consent action of an
// installation that still waits: nil when the owner may simply give it again.
// A done action stays pending until a declaration measured after it.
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
