package apiv3

import "strings"

// SessionState is the structural state of a session as the pulse, the session
// sheet and the delivery receipts show it. It is not the activity of the agent
// (working, waiting, idle) nor the presence of a person (available, busy, away).
type SessionState string

// Session states.
const (
	SessionStateListening     SessionState = "listening"
	SessionStateBusy          SessionState = "busy"
	SessionStateWillNotAnswer SessionState = "will_not_answer"
	SessionStateUnreachable   SessionState = "unreachable"
	SessionStateInactive      SessionState = "inactive"
	SessionStateEnded         SessionState = "ended"
	SessionStateHibernated    SessionState = "hibernated"
	SessionStateInterface     SessionState = "interface"
	SessionStateNoSession     SessionState = "no_session"
)

// AllSessionStates returns every session state.
func AllSessionStates() []SessionState {
	return []SessionState{
		SessionStateListening,
		SessionStateBusy,
		SessionStateWillNotAnswer,
		SessionStateUnreachable,
		SessionStateInactive,
		SessionStateEnded,
		SessionStateHibernated,
		SessionStateInterface,
		SessionStateNoSession,
	}
}

// Valid reports whether s is one of the closed list.
func (s SessionState) Valid() bool {
	switch s {
	case SessionStateListening,
		SessionStateBusy,
		SessionStateWillNotAnswer,
		SessionStateUnreachable,
		SessionStateInactive,
		SessionStateEnded,
		SessionStateHibernated,
		SessionStateInterface,
		SessionStateNoSession:
		return true
	default:
		return false
	}
}

// PulseScope selects which projects are included in the pulse launch tree.
type PulseScope string

// Pulse scopes.
const (
	PulseScopeDefault PulseScope = "default"
	PulseScopeProject PulseScope = "project"
	PulseScopeAll     PulseScope = "all"
)

// AllPulseScopes returns every pulse scope mode.
func AllPulseScopes() []PulseScope {
	return []PulseScope{PulseScopeDefault, PulseScopeProject, PulseScopeAll}
}

// Valid reports whether s is one of the closed list.
func (s PulseScope) Valid() bool {
	switch s {
	case PulseScopeDefault, PulseScopeProject, PulseScopeAll:
		return true
	default:
		return false
	}
}

// ParsePulseScope normalizes raw and reports whether it matches a PulseScope.
func ParsePulseScope(raw string) (PulseScope, bool) {
	s := PulseScope(strings.ToLower(strings.TrimSpace(raw)))
	if !s.Valid() {
		return "", false
	}
	return s, true
}

// PulseLaunchThread identifies a caller-readable thread in which a session was launched.
type PulseLaunchThread struct {
	ThreadID int64   `json:"thread_id"`
	Subject  string  `json:"subject"`
	Goal     *string `json:"goal,omitempty"`
}

// PulseTreeNode represents a live or standby session in a person's launch tree.
type PulseTreeNode struct {
	SessionID     int64              `json:"session_id"`
	Code          string             `json:"code"`
	Handle        string             `json:"handle"`
	Role          *string            `json:"role,omitempty"`
	State         SessionState       `json:"state"`
	Hibernated    bool               `json:"hibernated,omitempty"`
	Project       *string            `json:"project,omitempty"`
	Launcher      *string            `json:"launcher,omitempty"`
	LauncherHuman bool               `json:"launcher_human,omitempty"`
	LaunchThread  *PulseLaunchThread `json:"launch_thread,omitempty"`
	Children      []PulseTreeNode    `json:"children,omitempty"`
}

// PulsePersonTree holds the launch tree of sessions belonging to one person.
type PulsePersonTree struct {
	OwnerUserID int64           `json:"owner_user_id"`
	Person      string          `json:"person"`
	Roots       []PulseTreeNode `json:"roots"`
}
