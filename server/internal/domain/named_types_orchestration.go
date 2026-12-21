package domain

import "odea/shared/apiv3"

// ActionState aliases apiv3.ActionState so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type ActionState = apiv3.ActionState

// HandoffState aliases apiv3.HandoffState so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type HandoffState = apiv3.HandoffState

// AllHandoffStates returns every handoff state.
func AllHandoffStates() []HandoffState { return apiv3.AllHandoffStates() }

// HandoffTrigger aliases apiv3.HandoffTrigger so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type HandoffTrigger = apiv3.HandoffTrigger

// AllHandoffTriggers returns every handoff trigger.
func AllHandoffTriggers() []HandoffTrigger { return apiv3.AllHandoffTriggers() }

// HandoffReturnState aliases apiv3.HandoffReturnState so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type HandoffReturnState = apiv3.HandoffReturnState

// AllHandoffReturnStates returns every handoff return state.
func AllHandoffReturnStates() []HandoffReturnState { return apiv3.AllHandoffReturnStates() }

// PermissionRequestState aliases apiv3.PermissionRequestState so domain,
// httpapi, and connector share the closed list defined once in shared/apiv3.
type PermissionRequestState = apiv3.PermissionRequestState

// Permission request states.
const (
	PermissionRequestStateOpen              = apiv3.PermissionRequestStateOpen
	PermissionRequestStateAllowed           = apiv3.PermissionRequestStateAllowed
	PermissionRequestStateDenied            = apiv3.PermissionRequestStateDenied
	PermissionRequestStateExpired           = apiv3.PermissionRequestStateExpired
	PermissionRequestStateAnsweredElsewhere = apiv3.PermissionRequestStateAnsweredElsewhere
	PermissionRequestStateWithdrawn         = apiv3.PermissionRequestStateWithdrawn
	PermissionRequestStateCancelled         = apiv3.PermissionRequestStateCancelled
)

// PulseState aliases apiv3.PulseState so domain, httpapi, and connector share
// the closed list defined once in shared/apiv3.
type PulseState = apiv3.PulseState

// Pulse states.
const (
	PulseStateAliveIdle = apiv3.PulseStateAliveIdle
	PulseStateAliveBusy = apiv3.PulseStateAliveBusy
)

// AllPulseStates returns every connector pulse state.
func AllPulseStates() []PulseState { return apiv3.AllPulseStates() }

// CompatStatus aliases apiv3.CompatStatus so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type CompatStatus = apiv3.CompatStatus

// QuotaReliability aliases apiv3.QuotaReliability so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type QuotaReliability = apiv3.QuotaReliability

// Assumed reliability value (official and observed live in free_backoff.go).
const QuotaReliabilityAssumed = "assumed"

// ReconnectStep aliases apiv3.ReconnectStep so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type ReconnectStep = apiv3.ReconnectStep

// Reconnect flow steps.
const (
	ReconnectStepRequest      = "request"
	ReconnectStepLink         = "link"
	ReconnectStepCode         = "code"
	ReconnectStepVerification = "verification"
	ReconnectStepDone         = "done"
	ReconnectStepFailed       = "failed"
	ReconnectStepExpired      = "expired"
	ReconnectStepCancelled    = "cancelled"
)

// AllReconnectSteps returns every reconnect flow step.
func AllReconnectSteps() []ReconnectStep { return apiv3.AllReconnectSteps() }
