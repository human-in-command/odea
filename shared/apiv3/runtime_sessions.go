package apiv3

import (
	"bytes"
	"encoding/json"
	"time"
)

// SessionMetricsView is the `metrics` object of a session line. The measured
// shape carries all seventeen keys; the failed shape only the eight shared
// ones, so the two wire shapes are two structs behind one interface. A nil
// interface encodes to null, exactly like the former nil map value.
type SessionMetricsView interface {
	isSessionMetricsView()
	MetricsPercent() *int
}

// SessionMetricsMeasured is the measured shape: every key is always present,
// the nullable ones as null.
type SessionMetricsMeasured struct {
	Model                 *string `json:"model"`
	Nature                string  `json:"nature"`
	State                 string  `json:"state"`
	Reason                *string `json:"reason"`
	ContextUsed           *int    `json:"context_used"`
	ContextMax            *int    `json:"context_max"`
	ContextMaxSource      *string `json:"context_max_source"`
	ContextMaxReliability *string `json:"context_max_reliability"`
	ContextMaxNote        *string `json:"context_max_note"`
	Percent               *int    `json:"percent"`
	InTurnMeasured        *bool   `json:"in_turn_measured"`
	InTurn                *bool   `json:"in_turn"`
	MeasuredAt            *string `json:"measured_at"`
	MeasuredFor           *string `json:"measured_for"`
	AgeS                  *int    `json:"age_s"`
	Stale                 bool    `json:"stale"`
	ValueStale            bool    `json:"value_stale"`
}

func (SessionMetricsMeasured) isSessionMetricsView() {}

// MetricsPercent returns the measured context fill percentage, if known.
func (m SessionMetricsMeasured) MetricsPercent() *int { return m.Percent }

// SessionMetricsFailed is the failed shape: only the eight shared keys appear.
type SessionMetricsFailed struct {
	Model       *string `json:"model"`
	Nature      string  `json:"nature"`
	State       string  `json:"state"`
	Reason      *string `json:"reason"`
	MeasuredAt  *string `json:"measured_at"`
	ContextUsed *int    `json:"context_used"`
	ContextMax  *int    `json:"context_max"`
	Percent     *int    `json:"percent"`
}

func (SessionMetricsFailed) isSessionMetricsView() {}

// MetricsPercent returns the context fill percentage (nil on failed readings).
func (m SessionMetricsFailed) MetricsPercent() *int { return m.Percent }

func unmarshalSessionMetricsView(raw json.RawMessage) (SessionMetricsView, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	var probe struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(trimmed, &probe); err != nil {
		return nil, err
	}
	if probe.State == "failed" {
		var failed SessionMetricsFailed
		if err := json.Unmarshal(trimmed, &failed); err != nil {
			return nil, err
		}
		return failed, nil
	}
	var measured SessionMetricsMeasured
	if err := json.Unmarshal(trimmed, &measured); err != nil {
		return nil, err
	}
	return measured, nil
}

// CapabilityEntry describes one resolved capability entry for a machine,
// installation, or session.
type CapabilityEntry struct {
	State CapabilityAnswerState `json:"state"`
	Kind  CapabilityEntryKind   `json:"kind"`
	// The connector's free text; null when the server decided (see reason_code).
	Reason *string `json:"reason"`
	// The notice code the server decided (no_active_connector, not_declared, no_connector_host, session_ended, no_account_attached, tool_to_confirm, tool_excluded); null otherwise.
	ReasonCode  *string           `json:"reason_code"`
	Level       CapabilityLevel   `json:"level"`
	Via         *string           `json:"via,omitempty"`
	Reliability *QuotaReliability `json:"reliability,omitempty"`
	Precision   *string           `json:"precision,omitempty"`
	Modes       json.RawMessage   `json:"modes,omitempty"`
}

// ReasonText is the reason as text; "" when it is null.
func (e CapabilityEntry) ReasonText() string {
	if e.Reason == nil {
		return ""
	}
	return *e.Reason
}

// CapabilityDeclaration is the connector declaration metadata on a session.
// contract, declared_at, tool and version are null when unset.
type CapabilityDeclaration struct {
	Contract   json.RawMessage `json:"contract"`
	DeclaredAt *string         `json:"declared_at"`
	Tool       *string         `json:"tool"`
	Version    *string         `json:"version"`
}

// SessionWakeupSummary is the push wakeup status of a session. All fields
// are always present.
type SessionWakeupSummary struct {
	Mode   WakeMode     `json:"mode"`
	Reason string       `json:"reason"`
	Source WakeupSource `json:"source"`
	Yes    bool         `json:"yes"`
}

// SessionUsageSummary is the token usage summary of a session. at is null
// when no token measurement timestamp was recorded; cache_write and requests
// are null when unreported.
type SessionUsageSummary struct {
	At                *string      `json:"at"`
	CacheRead         int64        `json:"cache_read"`
	CacheWrite        *int64       `json:"cache_write"`
	CacheWriteMeasure MeasureState `json:"cache_write_measure"`
	Input             int64        `json:"input"`
	Output            int64        `json:"output"`
	Requests          *int         `json:"requests"`
	RequestsMeasure   MeasureState `json:"requests_measure"`
}

// SessionEffortSummary is the measured reasoning effort of a session.
// Level is the reasoning effort slug the tool/connector declared (for example
// "low", "xhigh", "refused-level"): the connector owns this free text, it is
// not a closed server list, so it stays a plain string.
type SessionEffortSummary struct {
	// exception: connector-owned reasoning-effort slug (free text), not a closed server list.
	Level  string `json:"level"`
	Source string `json:"source"`
}

// SessionQuotaWindow is one quota window measurement for a session's
// attached tool account. resets_at and utilization are null when unset.
type SessionQuotaWindow struct {
	MeasuredAt  string    `json:"measured_at"`
	ResetsAt    *string   `json:"resets_at"`
	Scope       string    `json:"scope"`
	Unit        QuotaUnit `json:"unit"`
	Utilization *float64  `json:"utilization"`
	Window      string    `json:"window"`
}

// SessionQuotaSummary is the quota summary of a session's tool account.
// windows is always [] (never null).
type SessionQuotaSummary struct {
	Provider    string               `json:"provider"`
	ToolAccount string               `json:"tool_account"`
	Windows     []SessionQuotaWindow `json:"windows"`
}

// SessionLaunchedThread is the thread linked to a launched session action.
type SessionLaunchedThread struct {
	ID      int64  `json:"id"`
	Subject string `json:"subject"`
}

// SessionLaunchedItem is one spawn/launch action initiated by a session.
// code, role, session_id and thread are null when unset.
type SessionLaunchedItem struct {
	ActionID     int64                  `json:"action_id"`
	Code         *string                `json:"code"`
	Declared     bool                   `json:"declared"`
	LastActivity string                 `json:"last_activity"`
	Role         *string                `json:"role"`
	SessionID    *int64                 `json:"session_id"`
	Since        string                 `json:"since"`
	Thread       *SessionLaunchedThread `json:"thread"`
}

// SessionCapabilitiesResponse is GET /api/v3/sessions/{session_id}/capabilities.
// declaration, effort, quota, source, usage and waiting are null when unset;
// launched is always [] (never null).
type SessionCapabilitiesResponse struct {
	AgentType         string                     `json:"agent_type"`
	Capabilities      map[string]CapabilityEntry `json:"capabilities"`
	Code              string                     `json:"code"`
	Declaration       *CapabilityDeclaration     `json:"declaration"`
	Effort            *SessionEffortSummary      `json:"effort"`
	Handle            string                     `json:"handle"`
	Launched          []SessionLaunchedItem      `json:"launched"`
	Metrics           SessionMetricsView         `json:"metrics"`
	Quota             *SessionQuotaSummary       `json:"quota"`
	SessionID         int64                      `json:"session_id"`
	Source            *CapabilitiesSource        `json:"source"`
	Usage             *SessionUsageSummary       `json:"usage"`
	VocabularyVersion int                        `json:"vocabulary_version"`
	Waiting           *string                    `json:"waiting"`
	WakeMode          WakeMode                   `json:"wake_mode"`
	Wakeup            SessionWakeupSummary       `json:"wakeup"`
}

// UnmarshalJSON decodes SessionCapabilitiesResponse including its polymorphic Metrics view.
func (r *SessionCapabilitiesResponse) UnmarshalJSON(data []byte) error {
	type alias SessionCapabilitiesResponse
	aux := struct {
		Metrics json.RawMessage `json:"metrics"`
		*alias
	}{alias: (*alias)(r)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	metrics, err := unmarshalSessionMetricsView(aux.Metrics)
	if err != nil {
		return err
	}
	r.Metrics = metrics
	return nil
}

// SessionServedWelcomeResponse is returned by GET /api/v3/sessions/{session_id}/served-welcome.
type SessionServedWelcomeResponse struct {
	SessionID     int64  `json:"session_id"`
	Tool          string `json:"tool"`
	Source        string `json:"source"`
	Body          string `json:"body"`
	Characters    int    `json:"characters"`
	Bytes         int    `json:"bytes"`
	MaxCharacters int    `json:"max_characters"`
	MaxBytes      int    `json:"max_bytes"`
	Short         bool   `json:"short"`
	ServedAt      string `json:"served_at"`
}

// SetSessionEffortResponse is returned by POST /api/v3/sessions/{session_id}/effort.
type SetSessionEffortResponse struct {
	ID        int64       `json:"id"`
	ActionID  int64       `json:"action_id"`
	State     ActionState `json:"state"`
	SessionID int64       `json:"session_id"`
	Reasoning string      `json:"reasoning"`
}

// LevelFallbackDetail is present when the requested cognitive level could not be served.
type LevelFallbackDetail struct {
	Requested string `json:"requested"`
	Obtained  string `json:"obtained"`
	Reason    string `json:"reason"`
	Line      string `json:"line"`
}

// LaunchResult is the wire response for a session launch action
// (POST /api/v3/threads/{thread_id}/sessions, POST /api/v3/sessions/launch,
// POST /api/v3/sessions/spawn).
type LaunchResult struct {
	ID             int64                `json:"id"`
	State          ActionState          `json:"state"`
	Action         Action               `json:"action"`
	ActionID       int64                `json:"action_id"`
	Tool           string               `json:"tool"`
	Model          string               `json:"model"`
	Rank           int                  `json:"rank"`
	ThreadID       *int64               `json:"thread_id,omitempty"`
	BriefMessageID *int64               `json:"brief_message_id,omitempty"`
	AttachedDocs   []AttachedDocSummary `json:"attached_docs,omitempty"`
	Effort         *string              `json:"effort,omitempty"`
	LevelFallback  *LevelFallbackDetail `json:"level_fallback,omitempty"`
	Provider       *string              `json:"provider,omitempty"`
	AccountLabel   *string              `json:"account_label,omitempty"`
	TaskContract   *TaskContract        `json:"task_contract,omitempty"`
	// What the data marks say of the thread the session joins.
	Warning *string `json:"warning,omitempty"`
}

// TerminateLaunchActionResponse is returned by POST /api/v3/actions/{action_id}/terminate.
type TerminateLaunchActionResponse struct {
	Action    Action `json:"action"`
	ActionID  int64  `json:"action_id"`
	Launch    int64  `json:"launch"`
	SessionID *int64 `json:"session_id,omitempty"`
}

// TerminateSessionResponse is returned by POST /api/v3/sessions/{session_id}/terminate.
type TerminateSessionResponse struct {
	Action    Action        `json:"action"`
	ActionID  int64         `json:"action_id"`
	SessionID int64         `json:"session_id"`
	Mode      TerminateMode `json:"mode"`
}

// HandoffFeedback describes the successor return state of a handoff.
type HandoffFeedback struct {
	State      HandoffReturnState `json:"state"`
	ReturnedAt *string            `json:"returned_at,omitempty"`
	Deadline   *string            `json:"deadline,omitempty"`
}

// Handoff is the wire representation of a session handoff.
type Handoff struct {
	ID                 int64            `json:"id"`
	SessionID          int64            `json:"session_id"`
	AgentID            int64            `json:"agent_id"`
	State              HandoffState     `json:"state"`
	RequesterKind      RequesterKind    `json:"requester_kind"`
	RequesterHandle    string           `json:"requester_handle"`
	Reason             *string          `json:"reason"`
	HandoffNote        *string          `json:"handoff_note"`
	ActionID           *int64           `json:"action_id"`
	SuccessorSessionID *int64           `json:"successor_session_id"`
	TriggerKind        HandoffTrigger   `json:"trigger_kind"`
	RequestedAt        string           `json:"requested_at"`
	DueAt              *string          `json:"due_at"`
	DepositedAt        *string          `json:"deposited_at"`
	DoneAt             *string          `json:"done_at"`
	AbandonedAt        *string          `json:"abandoned_at"`
	SeenAt             *string          `json:"seen_at"`
	Feedback           *HandoffFeedback `json:"feedback,omitempty"`
}

// HandoffDepositResponse is returned by POST /api/v3/sessions/{session_id}/handoff-note.
type HandoffDepositResponse struct {
	Handoff Handoff `json:"handoff"`
	Action  *Action `json:"action,omitempty"`
	Line    string  `json:"line"`
}

// HandoffRequestResponse is returned by POST /api/v3/sessions/{session_id}/handoffs.
type HandoffRequestResponse struct {
	Handoff       Handoff              `json:"handoff"`
	ID            int64                `json:"id"`
	Line          string               `json:"line"`
	LevelFallback *LevelFallbackDetail `json:"level_fallback,omitempty"`
}

// SendBreadcrumbResponse is returned by POST /api/v3/breadcrumbs.
type SendBreadcrumbResponse struct {
	ID        int64          `json:"id"`
	Kind      BreadcrumbKind `json:"kind"`
	Line      string         `json:"line"`
	ThreadID  *int64         `json:"thread_id"`
	To        string         `json:"to"`
	CreatedAt string         `json:"created_at"`
}

// BreadcrumbItem is one breadcrumb on the wire. Fields follow the sorted
// JSON names, the order the former map encoder used.
type BreadcrumbItem struct {
	CreatedAt string         `json:"created_at"`
	From      *string        `json:"from"`
	ID        int64          `json:"id"`
	Kind      BreadcrumbKind `json:"kind"`
	Line      string         `json:"line"`
	ThreadID  *int64         `json:"thread_id"`
}

// BreadcrumbsPageResponse is a page of breadcrumbs returned by GET /api/v3/breadcrumbs.
type BreadcrumbsPageResponse struct {
	HasMore    bool             `json:"has_more"`
	Items      []BreadcrumbItem `json:"items"`
	NextCursor *int64           `json:"next_cursor"`
}

// AgentFeedback is one agent or operator feedback entry returned by
// POST /api/v3/feedback, GET /api/v3/admin/feedback, and PATCH /api/v3/admin/feedback/{id}.
type AgentFeedback struct {
	ID          int64               `json:"id"`
	OwnerUserID *int64              `json:"owner_user_id,omitempty"`
	SessionID   *int64              `json:"session_id,omitempty"`
	ActorHandle string              `json:"actor_handle"`
	Category    string              `json:"category"`
	Title       string              `json:"title"`
	Detail      string              `json:"detail"`
	Command     string              `json:"command"`
	ThreadID    *int64              `json:"thread_id,omitempty"`
	Status      AgentFeedbackStatus `json:"status"`
	TriageNote  string              `json:"triage_note"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
}
