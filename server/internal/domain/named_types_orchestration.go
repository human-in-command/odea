package domain

// ActionState is the state of a connector action (actions.state).
type ActionState string

// AllActionStates returns every action state.
func AllActionStates() []ActionState {
	return []ActionState{
		ActionStateRequested, ActionStateRejected, ActionStateInProgress,
		ActionStateDone, ActionStateFailed, ActionStateCancelled,
	}
}

// Valid reports whether s is one of the closed list.
func (s ActionState) Valid() bool { return inList(s, AllActionStates()) }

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

// PermissionRequestState is the lifecycle state of a permission wait request.
type PermissionRequestState string

// Permission request states.
const (
	PermissionRequestStateOpen              PermissionRequestState = "open"
	PermissionRequestStateAllowed           PermissionRequestState = "allowed"
	PermissionRequestStateDenied            PermissionRequestState = "denied"
	PermissionRequestStateExpired           PermissionRequestState = "expired"
	PermissionRequestStateAnsweredElsewhere PermissionRequestState = "answered_elsewhere"
	PermissionRequestStateWithdrawn         PermissionRequestState = "withdrawn"
)

// AllPermissionRequestStates returns every permission request state.
func AllPermissionRequestStates() []PermissionRequestState {
	return []PermissionRequestState{
		PermissionRequestStateOpen,
		PermissionRequestStateAllowed,
		PermissionRequestStateDenied,
		PermissionRequestStateExpired,
		PermissionRequestStateAnsweredElsewhere,
		PermissionRequestStateWithdrawn,
	}
}

// Valid reports whether s is one of the closed list.
func (s PermissionRequestState) Valid() bool { return inList(s, AllPermissionRequestStates()) }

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
