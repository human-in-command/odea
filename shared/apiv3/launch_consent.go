package apiv3

import "slices"

// An absent field means the consent does not apply or cannot be told:
// the launch goes ahead.

// LaunchConsentKind names what the owner of the machine accepts.
type LaunchConsentKind string

const LaunchConsentUnpromptedActions LaunchConsentKind = "unprompted_actions"

// LaunchConsentState says whether the consent is already recorded.
type LaunchConsentState string

const (
	LaunchConsentRequired LaunchConsentState = "required"
	LaunchConsentGiven    LaunchConsentState = "given"
)

// LaunchConsent is the `launch_consent` field of an installation.
type LaunchConsent struct {
	Kind  LaunchConsentKind  `json:"kind"`
	State LaunchConsentState `json:"state"`
}

// An unknown consent is ignored, as the other declared facts are: it never fails
// the declaration.
func (c *LaunchConsent) Normalized() *LaunchConsent {
	if c == nil || !slices.Contains(AllLaunchConsentKinds(), c.Kind) || !slices.Contains(AllLaunchConsentStates(), c.State) {
		return nil
	}
	return &LaunchConsent{Kind: c.Kind, State: c.State}
}

const ActionLaunchConsentGive = "odea/host.consent.give"

func AllLaunchConsentKinds() []LaunchConsentKind {
	return []LaunchConsentKind{LaunchConsentUnpromptedActions}
}

func AllLaunchConsentStates() []LaunchConsentState {
	return []LaunchConsentState{LaunchConsentRequired, LaunchConsentGiven}
}

// LaunchConsentRequestState says how far the owner's consent is.
type LaunchConsentRequestState string

const (
	LaunchConsentRequestPending LaunchConsentRequestState = "pending"
	LaunchConsentRequestFailed  LaunchConsentRequestState = "failed"
)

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
