package messaging

import (
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// threadDetailResponse is a thread on the wire. Fields follow the sorted JSON
// names, the order the former map encoder used. The context fields (spaces,
// all_spaces, context_projects, awaits_me, my_wakeup) come from the thread's
// derived context.
type threadDetailResponse struct {
	Access              domain.ThreadAccess               `json:"access"`
	AccessEditable      bool                              `json:"access_editable"`
	AccessReason        *string                           `json:"access_reason"`
	AllSpaces           bool                              `json:"all_spaces"`
	ArchivedAt          *string                           `json:"archived_at"`
	AwaitsMe            bool                              `json:"awaits_me"`
	ClosedAt            *string                           `json:"closed_at"`
	ClosedBy            *string                           `json:"closed_by"`
	ClosedByCreator     *bool                             `json:"closed_by_creator"`
	ClosedReason        *domain.ThreadClosedReason        `json:"closed_reason"`
	Conclusion          *string                           `json:"conclusion"`
	ContextProjects     []string                          `json:"context_projects"`
	CreatedAt           string                            `json:"created_at"`
	CreatedBy           *httpx.AgentIdentityResponse      `json:"created_by"`
	CreatedByMe         bool                              `json:"created_by_me"`
	Crew                *apiv3.ThreadCrew                 `json:"crew,omitempty"`
	Decisions           []threadDecisionResponse          `json:"decisions"`
	DecisionsTotal      int                               `json:"decisions_total"`
	EndedWakeups        []threadWakeupResponse            `json:"ended_wakeups"`
	Goal                *string                           `json:"goal"`
	GoalDate            *string                           `json:"goal_date"`
	GoalMessagesSince   int                               `json:"goal_messages_since"`
	GoalReminders       int                               `json:"goal_reminders"`
	GoalReviewedAt      *string                           `json:"goal_reviewed_at"`
	GoalReviewedBy      *string                           `json:"goal_reviewed_by"`
	GoalStale           bool                              `json:"goal_stale"`
	Guests              []threadGuestResponse             `json:"guests"`
	HumanName           *string                           `json:"human_name"`
	HumanQuote          *string                           `json:"human_quote"`
	ID                  int64                             `json:"id"`
	LastActivityAt      string                            `json:"last_activity_at"`
	LastMessageID       *int64                            `json:"last_message_id"`
	Mandate             threadDetailMandateResponse       `json:"mandate"`
	Me                  threadCallerResponse              `json:"me"`
	MeParticipant       bool                              `json:"me_participant"`
	MyWakeup            bool                              `json:"my_wakeup"`
	Participants        []threadDetailParticipantResponse `json:"participants"`
	PendingInvitations  []pendingInviteResponse           `json:"pending_invitations"`
	PendingInvites      []pendingInviteResponse           `json:"pending_invites"`
	RefersTo            *int64                            `json:"refers_to"`
	ReopenedAt          *string                           `json:"reopened_at"`
	Scope               string                            `json:"scope"`
	Spaces              []string                          `json:"spaces"`
	State               domain.ThreadState                `json:"state"`
	Steps               apiv3.ThreadSteps                 `json:"steps"`
	StructureLink       *apiv3.StructureLink              `json:"structure_link,omitempty"`
	StructureOrigin     *apiv3.StructureOrigin            `json:"structure_origin,omitempty"`
	StructureAgreements []apiv3.StructureAgreement        `json:"structure_agreements,omitempty"`
	Subject             string                            `json:"subject"`
	SystemMessageID     *int64                            `json:"system_message_id,omitempty"`
	Team                *threadTeamResponse               `json:"team"`
	TeamVisibility      *string                           `json:"team_visibility"`
	Tier                domain.ThreadTier                 `json:"tier"`
	Tints               threadTintsResponse               `json:"tints"`
	Type                domain.ThreadType                 `json:"type"`
	VisibleTo           []string                          `json:"visible_to"`
	Wakeups             []threadWakeupResponse            `json:"wakeups"`
	// Unread names the context parts that could not be read.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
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
	Presence         threadDetailPresence       `json:"presence"`
	PresenceAt       *string                    `json:"presence_at"`
	PresenceNote     *string                    `json:"presence_note"`
	Provider         string                     `json:"provider,omitempty"`
	PublicNameSource *string                    `json:"public_name_source,omitempty"`
	ReadsFrom        int64                      `json:"reads_from"`
	Ref              string                     `json:"ref,omitempty"`
	Repo             *string                    `json:"repo"`
	RequestedLevel   *string                    `json:"requested_level"`
	Role             domain.ParticipantRole     `json:"role"`
	SessionCode      *string                    `json:"session_code"`
	SessionEndedAt   *string                    `json:"session_ended_at"`
	SessionID        *int64                     `json:"session_id"`
	SessionRole      *string                    `json:"session_role"`
	State            *domain.SessionState       `json:"state"`
	StructureSeat    *apiv3.ThreadStructureSeat `json:"structure_seat,omitempty"`
	TakeoverOf       *string                    `json:"takeover_of"`
	ToolAccountID    *int64                     `json:"tool_account_id,omitempty"`
	UserID           *int64                     `json:"user_id,omitempty"`
	WarningCode      *string                    `json:"warning_code"`
}

type threadWakeupResponse = apiv3.ThreadWakeup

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

type pendingInviteResponse = apiv3.PendingInvite

// threadHandoffResponse is the hibernation handoff of a session; a foreign
// agent only shows its state.
type threadHandoffResponse struct {
	HasNote *bool               `json:"has_note,omitempty"`
	ID      *int64              `json:"id,omitempty"`
	State   domain.HandoffState `json:"state"`
	Trigger *string             `json:"trigger,omitempty"`
}

type threadCallerResponse = apiv3.ThreadCaller

type threadDetailMandateResponse = apiv3.ThreadDetailMandate

type threadTintsResponse = apiv3.ThreadTints
