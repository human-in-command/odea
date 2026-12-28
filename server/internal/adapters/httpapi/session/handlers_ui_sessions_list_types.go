package session

import (
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// Typed JSON contract of GET /api/v3/ui/sessions. Every struct mirrors the exact
// key, order and nullability the previous untyped literals produced: nullable
// fields use pointers without omitempty (they serialize as null), keys that the
// untyped code added only conditionally use omitempty, and list fields are
// initialized non-nil so they serialize as [].

// uiSessionEffort is the "effort" object of a session row.
// Level is the reasoning-effort slug the connector reported: the connector
// owns this free text (it echoes the session's reasoning), it is not a closed
// server list, so it stays a plain string.
type uiSessionEffort struct {
	// exception: connector-owned reasoning-effort slug (free text), not a closed server list.
	Level  string `json:"level"`
	Source string `json:"source"`
}

// uiSessionOrigin reports whether the session was spawned by Odea.
type uiSessionOrigin struct {
	Agora bool `json:"agora"`
}

// uiSessionThreadRef is one thread participation of a session row; closed
// threads additionally carry their state.
type uiSessionThreadRef struct {
	ID            int64              `json:"id"`
	Subject       string             `json:"subject"`
	Participating bool               `json:"participating"`
	BySession     bool               `json:"by_session"`
	State         domain.ThreadState `json:"state,omitempty"`
}

// uiSessionThreads groups the open and closed thread participations.
type uiSessionThreads struct {
	Open   []uiSessionThreadRef `json:"open"`
	Closed []uiSessionThreadRef `json:"closed"`
}

// uiSessionLastActivity is the "last_activity" object of a session row.
type uiSessionLastActivity struct {
	At     string `json:"at"`
	Source string `json:"source"`
}

// uiSessionEndPolicy is the "end" object describing how the session may end.
// ReasonCode is a code from a closed list, never prose: the screen writes the
// sentence, in the language of the reader.
type uiSessionEndPolicy struct {
	Mode       domain.SessionEndMode `json:"mode"`
	Via        string                `json:"via,omitempty"`
	ReasonCode string                `json:"reason_code,omitempty"`
}

// uiSessionActionRef references a pending action targeting the session.
type uiSessionActionRef struct {
	ID          int64              `json:"id"`
	State       domain.ActionState `json:"state"`
	RequestedAt string             `json:"requested_at"`
	Level       domain.EffortLevel `json:"level,omitempty"`
}

// why a session will not answer for now (#895) — one state, one reason
type uiSessionAnswer struct {
	Reason domain.SessionAnswerReason `json:"reason"`
	// end of the pause that stops the subscription, when a reading carries one
	Until *string `json:"until"`
}

// uiSessionAnswerFrom: the answer to send, or nil when the session will answer.
func uiSessionAnswerFrom(a domain.SessionAnswer) *uiSessionAnswer {
	if a.WillAnswer() || strings.TrimSpace(a.Reason) == "" {
		return nil
	}
	return &uiSessionAnswer{Reason: domain.SessionAnswerReason(a.Reason), Until: usageTimeStrPtr(a.Until)}
}

// uiSessionHandoff summarizes the session's pending handoff, when any.
type uiSessionHandoff struct {
	ID      int64                 `json:"id"`
	State   domain.HandoffState   `json:"state"`
	HasNote bool                  `json:"has_note"`
	Trigger domain.HandoffTrigger `json:"trigger,omitempty"`
	Reason  string                `json:"reason,omitempty"`
}

// uiSessionTakeoverOf identifies the session this one took over.
type uiSessionTakeoverOf struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// uiSessionItem is one row of the "sessions" list (keys and order preserved).
type uiSessionItem struct {
	Usage         *uiSessionUsage `json:"usage"`
	ID            int64           `json:"id"`
	Code          string          `json:"code"`
	Role          *string         `json:"role"`
	DisplayName   string          `json:"display_name"`
	Agent         string          `json:"agent"`
	Handle        string          `json:"handle"`
	Machine       string          `json:"machine"`
	AgentType     string          `json:"agent_type"`
	Repo          string          `json:"repo"`
	Spaces        []string        `json:"spaces"`
	AllSpaces     bool            `json:"all_spaces"`
	HasFolder     bool            `json:"has_folder"`
	Tool          string          `json:"tool"`
	ToolAccountID *int64          `json:"tool_account_id"`
	Provider      *string         `json:"provider"`
	AccountLabel  *string         `json:"account_label"`
	// Effective billing tier of the session's tool account, null without one
	BillingTier *domain.BillingTier    `json:"billing_tier"`
	Waiting     *bool                  `json:"waiting"`
	Model       *string                `json:"model"`
	Effort      *uiSessionEffort       `json:"effort"`
	Level       *domain.CognitiveLevel `json:"level"`
	// Cognitive level explicitly requested when this session was spawned; absent or null when no level was requested.
	RequestedLevel      *string                   `json:"requested_level"`
	HotEffort           bool                      `json:"hot_effort"`
	RequestedEffort     *uiSessionActionRef       `json:"requested_effort"`
	Origin              uiSessionOrigin           `json:"origin"`
	Threads             uiSessionThreads          `json:"threads"`
	NoOpenThread        bool                      `json:"no_open_thread"`
	LastActivity        uiSessionLastActivity     `json:"last_activity"`
	LastSeenAt          string                    `json:"last_seen_at"`
	LastPulseAt         *string                   `json:"last_pulse_at"`
	WaitingUntil        *string                   `json:"waiting_until"`
	State               domain.SessionState       `json:"state"`
	Answer              *uiSessionAnswer          `json:"answer"`
	DeliveryBlocked     *string                   `json:"delivery_blocked"`
	StartedAt           string                    `json:"started_at"`
	EndedAt             *string                   `json:"ended_at"`
	EndReason           *apiv3.SessionEndReason   `json:"end_reason"`
	End                 uiSessionEndPolicy        `json:"end"`
	RequestedEnd        *uiSessionActionRef       `json:"requested_end"`
	Resume              *uiSessionResume          `json:"resume"`
	Metrics             *httpx.SessionMetricsView `json:"metrics"`
	CompactionRequested *uiSessionActionRef       `json:"compaction_requested"`
	Presence            *domain.PresenceState     `json:"presence"`
	PresenceNote        *string                   `json:"presence_note"`
	PresenceAt          *string                   `json:"presence_at"`
	Handoff             *uiSessionHandoff         `json:"handoff"`
	HandingOver         bool                      `json:"handing_over,omitempty"`
	TakeoverOf          *uiSessionTakeoverOf      `json:"takeover_of"`
	// What proves the identity of the session: its own secret, or the machine token alone.
	IdentityProof apiv3.SessionIdentityProof `json:"identity_proof"`
}

// uiSessionResume describes how a stopped session can be resumed.
type uiSessionResume struct {
	Key  *string `json:"key,omitempty"`
	Tool *string `json:"tool,omitempty"`
}

// uiSessionsListResponse is the top-level GET /api/v3/ui/sessions payload.
type uiSessionsListResponse struct {
	Sessions       []uiSessionItem                    `json:"sessions"`
	Open           int                                `json:"open"`
	Ended          int                                `json:"ended"`
	EndedSinceDays int                                `json:"ended_since_days"`
	Active         bool                               `json:"active"`
	AutoHandoff    *httpx.AutoHandoffSettingsResponse `json:"auto_handoff"`
	// Unread names the parts that could not be read. The list of codes can grow:
	// ignore one you do not know.
	Unread    []apiv3.UnreadPart               `json:"unread,omitempty"`
	Takeovers map[string]apiv3.SessionTakeover `json:"takeovers"`
	Shades    map[string]int                   `json:"shades,omitempty"`
}

// sessionPresenceFields extracts the presence-related fields of a session row.
func buildUISessionPresenceFields(presPtr *ports.SessionPresence) (*bool, *time.Time, *domain.PresenceState, *string, *time.Time) {
	if presPtr == nil {
		return nil, nil, nil, nil, nil
	}
	var presVal *domain.PresenceState
	var presNote *string
	if presPtr.Presence != "" {
		pv := domain.PresenceState(presPtr.Presence)
		presVal = &pv
	}
	if presPtr.PresenceNote != "" {
		pn := presPtr.PresenceNote
		presNote = &pn
	}
	return presPtr.InTurn, presPtr.LastPulseAt, presVal, presNote, presPtr.PresenceAt
}
