package apiv3

import "slices"

// Launch consent: what a tool waits for, once on a machine, before it can be
// launched there. A connector declares it on the installation; an absent field
// means it does not apply, or it cannot be told, and the launch goes ahead.

// LaunchConsentKind names what the owner of the machine accepts.
type LaunchConsentKind string

// LaunchConsentUnpromptedActions: the tool runs commands and edits files
// without asking first.
const LaunchConsentUnpromptedActions LaunchConsentKind = "unprompted_actions"

// LaunchConsentState says whether the consent is already recorded.
type LaunchConsentState string

const (
	// LaunchConsentRequired: the tool would refuse to be launched.
	LaunchConsentRequired LaunchConsentState = "required"
	// LaunchConsentGiven: the consent is recorded on the machine.
	LaunchConsentGiven LaunchConsentState = "given"
)

// LaunchConsent is the `launch_consent` field of an installation.
type LaunchConsent struct {
	Kind  LaunchConsentKind  `json:"kind"`
	State LaunchConsentState `json:"state"`
}

// Normalized returns a copy of c when its kind and its state are both in the
// closed lists, nil when c is nil or holds a value outside them: an unknown
// consent is ignored, as the other declared facts are, and never fails the
// declaration.
func (c *LaunchConsent) Normalized() *LaunchConsent {
	if c == nil || !slices.Contains(AllLaunchConsentKinds(), c.Kind) || !slices.Contains(AllLaunchConsentStates(), c.State) {
		return nil
	}
	return &LaunchConsent{Kind: c.Kind, State: c.State}
}

// ActionLaunchConsentGive is the connector action that records the consent of
// the machine's owner for the tool named in `parameters.tool`.
const ActionLaunchConsentGive = "odea/host.consent.give"

// AllLaunchConsentKinds is the closed list of LaunchConsentKind.
func AllLaunchConsentKinds() []LaunchConsentKind {
	return []LaunchConsentKind{LaunchConsentUnpromptedActions}
}

// AllLaunchConsentStates is the closed list of LaunchConsentState.
func AllLaunchConsentStates() []LaunchConsentState {
	return []LaunchConsentState{LaunchConsentRequired, LaunchConsentGiven}
}

// LaunchConsentRequestState says how far the owner's consent is.
type LaunchConsentRequestState string

const (
	// LaunchConsentRequestPending: asked of the connector, not yet declared back.
	LaunchConsentRequestPending LaunchConsentRequestState = "pending"
	// LaunchConsentRequestFailed: the connector could not record it.
	LaunchConsentRequestFailed LaunchConsentRequestState = "failed"
)

// AllLaunchConsentRequestStates is the closed list of LaunchConsentRequestState.
func AllLaunchConsentRequestStates() []LaunchConsentRequestState {
	return []LaunchConsentRequestState{LaunchConsentRequestPending, LaunchConsentRequestFailed}
}

// LaunchConsentRequest is the last consent the owner gave for an installation
// that still waits for it.
type LaunchConsentRequest struct {
	ActionID int64                     `json:"action_id"`
	State    LaunchConsentRequestState `json:"state"`
	// Reason is the connector's own words, when it failed.
	Reason string `json:"reason,omitempty"`
}

// LaunchConsentCard is one machine and tool that wait for the owner's consent,
// in For You.
type LaunchConsentCard struct {
	MachineID int64                 `json:"machine_id"`
	Machine   string                `json:"machine"`
	Tool      string                `json:"tool"`
	Kind      LaunchConsentKind     `json:"kind"`
	Request   *LaunchConsentRequest `json:"request,omitempty"`
}
