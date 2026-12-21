package messaging

import (
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// threadDetailResponse is a thread on the wire. Fields follow the sorted JSON
// names, the order the former map encoder used. The context fields (spaces,
// all_spaces, context_projects, awaits_me, my_wakeup) come from the thread's
// derived context.
type threadDetailResponse struct {
	Access             domain.ThreadAccess               `json:"access"`
	AccessEditable     bool                              `json:"access_editable"`
	AccessReason       *string                           `json:"access_reason"`
	AllSpaces          bool                              `json:"all_spaces"`
	ArchivedAt         *string                           `json:"archived_at"`
	AwaitsMe           bool                              `json:"awaits_me"`
	ClosedAt           *string                           `json:"closed_at"`
	ClosedBy           *string                           `json:"closed_by"`
	ClosedByCreator    *bool                             `json:"closed_by_creator"`
	ClosedReason       *domain.ThreadClosedReason        `json:"closed_reason"`
	Conclusion         *string                           `json:"conclusion"`
	ContextProjects    []string                          `json:"context_projects"`
	CreatedAt          string                            `json:"created_at"`
	CreatedBy          *httpx.AgentIdentityResponse      `json:"created_by"`
	CreatedByMe        bool                              `json:"created_by_me"`
	Decisions          []threadDecisionResponse          `json:"decisions"`
	DecisionsTotal     int                               `json:"decisions_total"`
	EndedWakeups       []threadWakeupResponse            `json:"ended_wakeups"`
	Goal               *string                           `json:"goal"`
	GoalDate           *string                           `json:"goal_date"`
	GoalMessagesSince  int                               `json:"goal_messages_since"`
	GoalReviewedAt     *string                           `json:"goal_reviewed_at"`
	GoalReviewedBy     *string                           `json:"goal_reviewed_by"`
	GoalStale          bool                              `json:"goal_stale"`
	Guests             []threadGuestResponse             `json:"guests"`
	HumanName          *string                           `json:"human_name"`
	HumanQuote         *string                           `json:"human_quote"`
	ID                 int64                             `json:"id"`
	LastActivityAt     string                            `json:"last_activity_at"`
	LastMessageID      *int64                            `json:"last_message_id"`
	Mandate            threadDetailMandateResponse       `json:"mandate"`
	Me                 threadCallerResponse              `json:"me"`
	MeParticipant      bool                              `json:"me_participant"`
	MyWakeup           bool                              `json:"my_wakeup"`
	Participants       []threadDetailParticipantResponse `json:"participants"`
	PendingInvitations []pendingInviteResponse           `json:"pending_invitations"`
	PendingInvites     []pendingInviteResponse           `json:"pending_invites"`
	RefersTo           *int64                            `json:"refers_to"`
	ReopenedAt         *string                           `json:"reopened_at"`
	Scope              string                            `json:"scope"`
	Spaces             []string                          `json:"spaces"`
	State              domain.ThreadState                `json:"state"`
	Subject            string                            `json:"subject"`
	SystemMessageID    *int64                            `json:"system_message_id,omitempty"`
	Team               *threadTeamResponse               `json:"team"`
	TeamVisibility     *string                           `json:"team_visibility"`
	Tier               domain.ThreadTier                 `json:"tier"`
	Tints              threadTintsResponse               `json:"tints"`
	Type               domain.ThreadType                 `json:"type"`
	VisibleTo          []string                          `json:"visible_to"`
	Wakeups            []threadWakeupResponse            `json:"wakeups"`
}

// threadDetailPresence is the presence of a thread participant: either a
// presenceString for a session or a threadDetailUserPresence for a human.
type threadDetailPresence interface {
	isThreadDetailPresence()
}

type presenceString string

func (presenceString) isThreadDetailPresence() {}

// threadDetailUserPresence is a human's presence as a thread participant
// carries it: the same JSON object as the presence it embeds.
type threadDetailUserPresence struct{ *httpx.UiUserPresence }

func (threadDetailUserPresence) isThreadDetailPresence() {}

// threadDetailParticipantResponse is one participant of a thread. The fields
// display_name to ref only appear for a foreign agent (display_name also for
// an agent with a display name), account_label, provider and tool_account_id
// for an own session, and user_id and the last message fields for a human.
type threadDetailParticipantResponse struct {
	AccountLabel      string                                `json:"account_label,omitempty"`
	Activity          *httpx.SessionActivityView            `json:"activity"`
	AddedBy           *string                               `json:"added_by"`
	AgentType         string                                `json:"agent_type"`
	Answer            *httpx.SessionAnswerView              `json:"answer"`
	Capabilities      *httpx.SessionCapabilitiesSummaryJSON `json:"capabilities"`
	DisplayName       *string                               `json:"display_name,omitempty"`
	Effort            *string                               `json:"effort"`
	External          bool                                  `json:"external,omitempty"`
	Handle            *string                               `json:"handle"`
	Handoff           *threadHandoffResponse                `json:"handoff"`
	Hibernated        bool                                  `json:"hibernated"`
	InTurn            *bool                                 `json:"in_turn"`
	IsMine            bool                                  `json:"is_mine"`
	JoinedAt          string                                `json:"joined_at"`
	LastMessageAt     *string                               `json:"last_message_at,omitempty"`
	LastMessageSinceS *int64                                `json:"last_message_since_s,omitempty"`
	Launch            *string                               `json:"launch"`
	Level             *domain.CognitiveLevel                `json:"level"`
	Machine           *string                               `json:"machine"`
	// null: nil when the participant has no active session.
	Metrics          httpx.SessionMetricsView `json:"metrics"`
	Model            *string                  `json:"model"`
	Name             string                   `json:"name"`
	OwnerDisplayName string                   `json:"owner_display_name,omitempty"`
	// null: nil when the participant has no presence reading.
	Presence         threadDetailPresence   `json:"presence"`
	PresenceAt       *string                `json:"presence_at"`
	PresenceNote     *string                `json:"presence_note"`
	Provider         string                 `json:"provider,omitempty"`
	PublicNameSource *string                `json:"public_name_source,omitempty"`
	ReadsFrom        int64                  `json:"reads_from"`
	Ref              string                 `json:"ref,omitempty"`
	Repo             *string                `json:"repo"`
	RequestedLevel   *string                `json:"requested_level"`
	Role             domain.ParticipantRole `json:"role"`
	SessionCode      *string                `json:"session_code"`
	SessionEndedAt   *string                `json:"session_ended_at"`
	SessionID        *int64                 `json:"session_id"`
	SessionRole      *string                `json:"session_role"`
	State            *domain.SessionState   `json:"state"`
	TakeoverOf       *string                `json:"takeover_of"`
	ToolAccountID    *int64                 `json:"tool_account_id,omitempty"`
	UserID           *int64                 `json:"user_id,omitempty"`
	WarningCode      *string                `json:"warning_code"`
}

// threadWakeupResponse is one wakeup set on a thread.
type threadWakeupResponse struct {
	Body               string             `json:"body"`
	Cadence            string             `json:"cadence"`
	Days               *string            `json:"days"`
	EndLabel           string             `json:"end_label"`
	EndReason          *string            `json:"end_reason"`
	EndsAt             string             `json:"ends_at"`
	FinishedAt         *string            `json:"finished_at"`
	FinishedLabel      *string            `json:"finished_label"`
	FireCount          int                `json:"fire_count"`
	FirstAtTime        string             `json:"first_at_time"`
	IntervalSeconds    *int               `json:"interval_seconds"`
	LastAtTime         *string            `json:"last_at_time"`
	LastDeliveredAt    *string            `json:"last_delivered_at"`
	LastDeliveredCount *int               `json:"last_delivered_count"`
	MaxFires           int                `json:"max_fires"`
	MaxTimes           int                `json:"max_times"`
	NextAt             *string            `json:"next_at"`
	NextLabel          *string            `json:"next_label"`
	Number             int64              `json:"number"`
	SetBy              *string            `json:"set_by"`
	SetBySession       *string            `json:"set_by_session"`
	SetOn              string             `json:"set_on"`
	State              domain.WakeupState `json:"state"`
	ThreadID           int64              `json:"thread_id"`
	Times              int                `json:"times"`
}

// threadGuestResponse is a guest (gateway) on a thread; presence is null until it is activated.
type threadGuestResponse struct {
	ActivatedAt *string                  `json:"activated_at"`
	ExpiresOn   string                   `json:"expires_on"`
	History     string                   `json:"history"`
	Name        string                   `json:"name"`
	Permissions string                   `json:"permissions"`
	Presence    *httpx.UIGatewayPresence `json:"presence"`
	SeenAt      *string                  `json:"seen_at"`
	State       domain.GatewayState      `json:"state"`
}

// pendingInviteResponse is an invitation awaiting an answer: an agent invite
// the owner decides on (owner_name to requester_handle, can_decide, a null
// expires_at) or a pending invitation (state, an expiry).
type pendingInviteResponse struct {
	Agent            string                    `json:"agent"`
	CanDecide        *bool                     `json:"can_decide,omitempty"`
	CreatedAt        string                    `json:"created_at"`
	ExpiresAt        *string                   `json:"expires_at"`
	ID               int64                     `json:"id"`
	OwnerName        *string                   `json:"owner_name,omitempty"`
	OwnerUserID      *int64                    `json:"owner_user_id,omitempty"`
	PublicNameSource *string                   `json:"public_name_source,omitempty"`
	RequesterHandle  *string                   `json:"requester_handle,omitempty"`
	State            domain.InvitePendingState `json:"state,omitempty"`
	TargetAgentID    int64                     `json:"target_agent_id"`
	TargetAgentName  string                    `json:"target_agent_name"`
}

// threadHandoffResponse is the hibernation handoff of a session; a foreign
// agent only shows its state.
type threadHandoffResponse struct {
	HasNote *bool               `json:"has_note,omitempty"`
	ID      *int64              `json:"id,omitempty"`
	State   domain.HandoffState `json:"state"`
	Trigger *string             `json:"trigger,omitempty"`
}

// threadCallerResponse says whether the caller takes part in the thread, as
// which role and from which message.
type threadCallerResponse struct {
	Participant bool                    `json:"participant"`
	ReadsFrom   *int64                  `json:"reads_from"`
	Role        *domain.ParticipantRole `json:"role"`
}

// threadDetailMandateResponse is the mandate of a thread.
type threadDetailMandateResponse struct {
	Holder *httpx.AgentIdentityResponse `json:"holder"`
	Mode   domain.ThreadMandateMode     `json:"mode"`
	Since  *string                      `json:"since"`
}

// threadTintsResponse is the colour slots of the repos of a thread; takeovers is always empty.
type threadTintsResponse struct {
	Colors    map[string]string   `json:"colors"`
	Slots     map[string]int      `json:"slots"`
	Takeovers map[string]struct{} `json:"takeovers"`
}
