package domain

import "odea/shared/apiv3"

// ActionState aliases apiv3.ActionState so domain, httpapi, and connector
// share the closed list defined once in shared/apiv3.
type ActionState = apiv3.ActionState

// HandoffState is the state of a session handoff (handoffs.state).
type HandoffState string

// AllHandoffStates returns every handoff state.
func AllHandoffStates() []HandoffState {
	return []HandoffState{
		HandoffStateNote, HandoffStateLaunch, HandoffStateHibernated,
		HandoffStateDone, HandoffStateAbandoned,
	}
}

// Valid reports whether s is one of the closed list.
func (s HandoffState) Valid() bool { return inList(s, AllHandoffStates()) }

// HandoffTrigger is what started a handoff (handoffs.trigger_kind).
type HandoffTrigger string

// AllHandoffTriggers returns every handoff trigger.
func AllHandoffTriggers() []HandoffTrigger {
	return []HandoffTrigger{HandoffTriggerManual, HandoffTriggerAuto, HandoffTriggerHibernate}
}

// Valid reports whether t is one of the closed list.
func (t HandoffTrigger) Valid() bool { return inList(t, AllHandoffTriggers()) }

// HandoffReturnState is the successor return state of a completed handoff.
type HandoffReturnState string

// AllHandoffReturnStates returns every handoff return state.
func AllHandoffReturnStates() []HandoffReturnState {
	return []HandoffReturnState{
		HandoffReturnReturned,
		HandoffReturnExpected,
		HandoffReturnSilent,
	}
}

// Valid reports whether s is one of the closed list.
func (s HandoffReturnState) Valid() bool { return inList(s, AllHandoffReturnStates()) }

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

// PulseState is the live activity state reported by a connector pulse.
type PulseState string

// Pulse states.
const (
	PulseStateAliveIdle PulseState = "alive_idle"
	PulseStateAliveBusy PulseState = "alive_busy"
)

// AllPulseStates returns every connector pulse state.
func AllPulseStates() []PulseState {
	return []PulseState{PulseStateAliveIdle, PulseStateAliveBusy}
}

// Valid reports whether s is one of the closed list.
func (s PulseState) Valid() bool { return inList(s, AllPulseStates()) }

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
