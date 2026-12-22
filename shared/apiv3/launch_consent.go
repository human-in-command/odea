package apiv3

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
