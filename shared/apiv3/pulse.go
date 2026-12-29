package apiv3

import (
	"encoding/json"
	"strings"
)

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

type PulseSessionActivity struct {
	OpenThreads            int     `json:"open_threads"`
	ActiveOpenThreads      int     `json:"active_open_threads"`
	Interlocutors          int     `json:"interlocutors"`
	MessagesSent           int     `json:"messages_sent"`
	MessagesReceived       int     `json:"messages_received"`
	WindowS                int     `json:"window_s"`
	WindowMessagesSent     int     `json:"window_messages_sent"`
	WindowMessagesReceived int     `json:"window_messages_received"`
	MessagesPerHour        float64 `json:"messages_per_hour"`
}

// PulseTreeNode represents a live or standby session in a person's launch tree.
type PulseTreeNode struct {
	SessionID     int64                 `json:"session_id"`
	Code          string                `json:"code"`
	Handle        string                `json:"handle"`
	Role          *string               `json:"role,omitempty"`
	State         SessionState          `json:"state"`
	Hibernated    bool                  `json:"hibernated,omitempty"`
	Project       *string               `json:"project,omitempty"`
	Launcher      *string               `json:"launcher,omitempty"`
	LauncherHuman bool                  `json:"launcher_human,omitempty"`
	LaunchThread  *PulseLaunchThread    `json:"launch_thread,omitempty"`
	Activity      *PulseSessionActivity `json:"activity,omitempty"`
	Children      []PulseTreeNode       `json:"children,omitempty"`
}

// PulsePersonTree holds the launch tree of sessions belonging to one person.
type PulsePersonTree struct {
	OwnerUserID int64           `json:"owner_user_id"`
	Person      string          `json:"person"`
	Roots       []PulseTreeNode `json:"roots"`
}

// PulseZCodeSessionLimits holds inactivity and expiration limits for zcode sessions.
type PulseZCodeSessionLimits struct {
	InactiveAfterMin float64 `json:"inactive_after_min"`
	ExpireAfterH     float64 `json:"expire_after_h"`
}

// PulseSessionsByType holds per-tool session lifecycle windows reported in GET /api/v3/pulse.
type PulseSessionsByType struct {
	ZCode PulseZCodeSessionLimits `json:"zcode"`
}

// PulseMachine summarizes one machine in GET /api/v3/pulse.
type PulseMachine struct {
	Machine   string      `json:"machine"`
	Kind      MachineKind `json:"kind"`
	Agents    []string    `json:"agents"`
	Listening int         `json:"listening"`
}

// PulseWakeup describes the effective wakeup capability of a pulse session.
type PulseWakeup struct {
	Mode   EffectiveWakeMode `json:"mode"`
	Source string            `json:"source"`
	Yes    bool              `json:"yes"`
	Reason string            `json:"reason"`
}

// PulseDisconnection describes an active tool disconnection on a pulse session.
type PulseDisconnection struct {
	Text    string  `json:"text"`
	Since   *string `json:"since"`
	Tool    string  `json:"tool"`
	Machine string  `json:"machine"`
}

// PulseDeliveryBlocked describes why a connector refuses to deliver to a session.
type PulseDeliveryBlocked struct {
	Reason string  `json:"reason"`
	Since  *string `json:"since"`
}

// PulseHandoffState describes the active handoff state of a pulse session.
type PulseHandoffState struct {
	State HandoffState `json:"state"`
}

// PulseAnswer states why a session will not answer for now (#895).
type PulseAnswer struct {
	Reason string  `json:"reason"`
	Until  *string `json:"until"`
}

// PulseSession is one open session inside an agent entry of GET /api/v3/pulse.
type PulseSession struct {
	SessionID       int64                 `json:"session_id"`
	Code            string                `json:"code"`
	Role            *string               `json:"role"`
	State           SessionState          `json:"state"`
	InTurn          *bool                 `json:"in_turn"`
	WakeMode        WakeMode              `json:"wake_mode"`
	EffectiveMode   EffectiveWakeMode     `json:"effective_mode"`
	Wakeup          PulseWakeup           `json:"wakeup"`
	Adapter         string                `json:"adapter"`
	SessionKey      string                `json:"session_key"`
	StartedAt       string                `json:"started_at"`
	LastSeenAt      string                `json:"last_seen_at"`
	LastPulseAt     *string               `json:"last_pulse_at"`
	PulseState      *PulseState           `json:"pulse_state"`
	WaitingUntil    *string               `json:"waiting_until"`
	Deliverer       *string               `json:"deliverer"`
	LastReadAt      *string               `json:"last_read_at"`
	ThreadsListened int                   `json:"threads_listened"`
	RelaunchOf      *int64                `json:"relaunch_of"`
	RelaunchState   RelaunchState         `json:"relaunch_state"`
	RelaunchOfCode  *string               `json:"relaunch_of_code"`
	PID             *int                  `json:"pid"`
	CWD             *string               `json:"cwd"`
	Presence        *PresenceState        `json:"presence"`
	PresenceNote    *string               `json:"presence_note"`
	PresenceAt      *string               `json:"presence_at"`
	Metrics         *SessionMetricsView   `json:"metrics"`
	End             *string               `json:"end"`
	Disconnection   *PulseDisconnection   `json:"disconnection"`
	DeliveryBlocked *PulseDeliveryBlocked `json:"delivery_blocked"`
	Answer          *PulseAnswer          `json:"answer"`
	Spaces          []string              `json:"spaces"`
	AllSpaces       bool                  `json:"all_spaces"`
	Hibernated      *bool                 `json:"hibernated,omitempty"`
	Handoff         *PulseHandoffState    `json:"handoff,omitempty"`
	HandingOver     bool                  `json:"handing_over,omitempty"`
	Machine         *string               `json:"machine,omitempty"`
	ToolAccountID   *int64                `json:"tool_account_id,omitempty"`
	Provider        *string               `json:"provider,omitempty"`
	AccountLabel    *string               `json:"account_label,omitempty"`
	Model           *string               `json:"model,omitempty"`
	Activity        *PulseSessionActivity `json:"activity,omitempty"`
}

// UnmarshalJSON decodes PulseSession including its optional polymorphic Metrics view.
func (s *PulseSession) UnmarshalJSON(data []byte) error {
	type alias PulseSession
	aux := struct {
		Metrics json.RawMessage `json:"metrics"`
		*alias
	}{alias: (*alias)(s)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	metrics, err := unmarshalSessionMetricsView(aux.Metrics)
	if err != nil {
		return err
	}
	if metrics != nil {
		s.Metrics = &metrics
	} else {
		s.Metrics = nil
	}
	return nil
}

// PulseAgentItem is one agent entry in GET /api/v3/pulse.
type PulseAgentItem struct {
	Handle          string         `json:"handle"`
	Name            string         `json:"name"`
	Machine         string         `json:"machine"`
	AgentType       string         `json:"agent_type"`
	Repo            string         `json:"repo"`
	CreatedAt       string         `json:"created_at"`
	LastSeenAt      string         `json:"last_seen_at"`
	State           SessionState   `json:"state"`
	ThreadsListened int            `json:"threads_listened"`
	Sessions        []PulseSession `json:"sessions"`
	SessionsEnded   int            `json:"sessions_ended"`
}

// PulseResponse is returned by GET /api/v3/pulse.
type PulseResponse struct {
	Items                   []PulseAgentItem       `json:"items"`
	Total                   int                    `json:"total"`
	HasMore                 bool                   `json:"has_more"`
	NextCursor              *string                `json:"next_cursor"`
	Machines                []PulseMachine         `json:"machines"`
	Trees                   []PulsePersonTree      `json:"trees"`
	Scope                   PulseScope             `json:"scope,omitempty"`
	ScopeProject            *string                `json:"scope_project,omitempty"`
	HiddenListeningSessions *int                   `json:"hidden_listening_sessions,omitempty"`
	ScheduledWakeups        []PulseScheduledWakeup `json:"scheduled_wakeups,omitempty"`
	WindowS                 int                    `json:"window_s"`
	ExpireAfterH            int                    `json:"expire_after_h"`
	SessionsByType          PulseSessionsByType    `json:"sessions_by_type"`
	// Unread names the parts that could not be read. The list of codes can grow:
	// ignore one you do not know.
	Unread []UnreadPart `json:"unread,omitempty"`
}
