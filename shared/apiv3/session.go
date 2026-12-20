package apiv3

import "encoding/json"

// WakeMode is how a session is woken for a message: the connector pushes it, or
// the session polls on its own schedule.
type WakeMode string

// Wake modes.
const (
	WakeModePush WakeMode = "push"
	WakeModePoll WakeMode = "poll"
)

// AllWakeModes returns every wake mode.
func AllWakeModes() []WakeMode { return []WakeMode{WakeModePush, WakeModePoll} }

// Valid reports whether m is one of the closed list.
func (m WakeMode) Valid() bool {
	switch m {
	case WakeModePush, WakeModePoll:
		return true
	default:
		return false
	}
}

// PresenceState is the self-declared presence of a running session.
type PresenceState string

// Presence states.
const (
	PresenceStateAvailable PresenceState = "available"
	PresenceStateBusy      PresenceState = "busy"
	PresenceStateAway      PresenceState = "away"
)

// AllPresenceStates returns every session presence state.
func AllPresenceStates() []PresenceState {
	return []PresenceState{PresenceStateAvailable, PresenceStateBusy, PresenceStateAway}
}

// Valid reports whether s is one of the closed list.
func (s PresenceState) Valid() bool {
	switch s {
	case PresenceStateAvailable, PresenceStateBusy, PresenceStateAway:
		return true
	default:
		return false
	}
}

// RelaunchState is the relaunch status of a session in pulse.
type RelaunchState string

// Relaunch states.
const (
	RelaunchStateNone      RelaunchState = "none"
	RelaunchStateParallel  RelaunchState = "parallel"
	RelaunchStateQuestion  RelaunchState = "question"
	RelaunchStateRestarted RelaunchState = "restarted"
)

// AllRelaunchStates returns every session relaunch state.
func AllRelaunchStates() []RelaunchState {
	return []RelaunchState{
		RelaunchStateNone,
		RelaunchStateParallel,
		RelaunchStateQuestion,
		RelaunchStateRestarted,
	}
}

// Valid reports whether s is one of the closed list.
func (s RelaunchState) Valid() bool {
	switch s {
	case RelaunchStateNone, RelaunchStateParallel, RelaunchStateQuestion, RelaunchStateRestarted:
		return true
	default:
		return false
	}
}

// Session is the wire representation of a session shared between the server
// (/api/v3/sessions*, /api/v3/connector/sessions) and the connector.
type Session struct {
	ID            int64         `json:"id"`
	SessionID     int64         `json:"session_id"`
	Code          string        `json:"code"`
	Handle        string        `json:"handle"`
	Name          string        `json:"name"`
	AgentType     string        `json:"agent_type"`
	Adapter       string        `json:"adapter"`
	SessionKey    *string       `json:"session_key"`
	PID           *int          `json:"pid"`
	Machine       string        `json:"machine"`
	Repo          string        `json:"repo"`
	Role          string        `json:"role"`
	WakeMode      WakeMode      `json:"wake_mode"`
	RelaunchState RelaunchState `json:"relaunch_state"`
	StartedAt     string        `json:"started_at"`
	LastSeenAt    string        `json:"last_seen_at"`
	// Carries the requester's free-form output_schema JSONB.
	TaskContract json.RawMessage             `json:"task_contract,omitempty"`
	Deliverer    OptionalNull[string]        `json:"deliverer,omitzero"`
	MeasuredAt   OptionalNull[string]        `json:"measured_at,omitzero"`
	Presence     OptionalNull[PresenceState] `json:"presence,omitzero"`
	PresenceNote OptionalNull[string]        `json:"presence_note,omitzero"`
	PresenceAt   OptionalNull[string]        `json:"presence_at,omitzero"`
}

// ConnectorSessionsResponse is returned by GET /api/v3/connector/sessions.
type ConnectorSessionsResponse struct {
	Machine  string    `json:"machine"`
	Sessions []Session `json:"sessions"`
}
