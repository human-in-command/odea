package apiv3

import "encoding/json"

func (*AgentIdentity) isAnnouncementTakenBy() {}

// AnnouncementTeam identifies the team owning an announcement.
type AnnouncementTeam struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// AnnouncementTakenBy is the taker of an announcement: either *AgentIdentity
// or AnnouncementTakenBySession when the agent is unknown.
type AnnouncementTakenBy interface {
	isAnnouncementTakenBy()
}

// AnnouncementTakenBySession is taken_by when the taking agent could not be loaded.
type AnnouncementTakenBySession struct {
	SessionID *int64 `json:"session_id"`
}

func (AnnouncementTakenBySession) isAnnouncementTakenBy() {}

// Announcement is the announcement of a message: who took it, if anyone.
// taken_by is the taker's identity object, or only their session id when the
// agent is unknown; null while the announcement is open.
type Announcement struct {
	Mine           bool                  `json:"mine"`
	State          AnnouncementWireState `json:"state"`
	TakenAt        *string               `json:"taken_at"`
	TakenBy        AnnouncementTakenBy   `json:"taken_by"`
	TakenByAgent   *int64                `json:"taken_by_agent"`
	TakenBySession *int64                `json:"taken_by_session"`
	Team           AnnouncementTeam      `json:"team"`
	TeamID         int64                 `json:"team_id"`
}

// AnnouncementOpen is the initial open announcement state on a newly posted request.
type AnnouncementOpen struct {
	State  AnnouncementState `json:"state"`
	TeamID *int64            `json:"team_id"`
}

// RequestStatus is one recipient's status on a request message.
type RequestStatus struct {
	ID               int64               `json:"id"`
	MessageID        int64               `json:"message_id"`
	AgentID          int64               `json:"agent_id"`
	SessionID        *int64              `json:"session_id"`
	SessionCode      *string             `json:"session_code"`
	Recipient        string              `json:"recipient"`
	Line             string              `json:"line"`
	State            WelcomeRequestState `json:"state"`
	StartedAt        *string             `json:"started_at"`
	ETAMinutes       *int                `json:"eta_minutes"`
	DoneAt           *string             `json:"done_at"`
	ClosedAt         *string             `json:"closed_at,omitempty"`
	ClosedCause      *RequestClosedCause `json:"closed_cause,omitempty"`
	Result           *string             `json:"result"`
	AnswerOptions    []int               `json:"answer_options,omitempty"`
	AnswerText       *string             `json:"answer_text,omitempty"`
	AnsweredAt       *string             `json:"answered_at,omitempty"`
	LeftAt           *string             `json:"left_at,omitempty"`
	Ref              *string             `json:"ref,omitempty"`
	PublicNameSource *string             `json:"public_name_source,omitempty"`
	OwnerDisplayName *string             `json:"owner_display_name,omitempty"`
	External         *bool               `json:"external,omitempty"`
}

// MessageRequest is the request metadata attached to a posted message.
type MessageRequest struct {
	Statuses     []RequestStatus    `json:"statuses"`
	Recipients   []RequestStatus    `json:"recipients"`
	Open         int                `json:"open"`
	Text         string             `json:"text"`
	AnswerMode   QuestionAnswerMode `json:"answer_mode,omitempty"`
	Urgency      QuestionUrgency    `json:"urgency,omitempty"`
	ExpiresAt    *string            `json:"expires_at,omitempty"`
	ExpiredAt    *string            `json:"expired_at,omitempty"`
	Options      json.RawMessage    `json:"options,omitempty"`
	Recommended  *int               `json:"recommended,omitempty"`
	Announcement *AnnouncementOpen  `json:"announcement,omitempty"`
}

// Withdrawal describes a request withdrawal.
type Withdrawal struct {
	Reason      string `json:"reason"`
	WithdrawnAt string `json:"withdrawn_at"`
	WithdrawnBy string `json:"withdrawn_by"`
}

// WithdrawRequestResponse is returned by POST /api/v3/requests/{message_id}/withdraw.
type WithdrawRequestResponse struct {
	RequestID       int64      `json:"request_id"`
	ThreadID        int64      `json:"thread_id"`
	Withdrawal      Withdrawal `json:"withdrawal"`
	SystemMessageID int64      `json:"system_message_id"`
}

// AnnouncementTaken is the announcement state after being taken.
type AnnouncementTaken struct {
	State     AnnouncementState `json:"state"`
	TakenBy   string            `json:"taken_by"`
	TakenAt   string            `json:"taken_at"`
	Team      AnnouncementTeam  `json:"team"`
	SessionID *int64            `json:"session_id"`
	Mine      bool              `json:"mine"`
}

// TakeAnnouncementResponse is returned by POST /api/v3/requests/{message_id}/take.
type TakeAnnouncementResponse struct {
	RequestID       int64             `json:"request_id"`
	ThreadID        int64             `json:"thread_id"`
	LiaisonThreadID *int64            `json:"liaison_thread_id"`
	Announcement    AnnouncementTaken `json:"announcement"`
}

// AnnouncementReleased is the announcement state after being released.
type AnnouncementReleased struct {
	State      AnnouncementState `json:"state"`
	ReleasedAt *string           `json:"released_at"`
	Team       AnnouncementTeam  `json:"team"`
	Mine       bool              `json:"mine"`
}

// ReleaseAnnouncementResponse is returned by POST /api/v3/requests/{message_id}/release.
type ReleaseAnnouncementResponse struct {
	RequestID    int64                `json:"request_id"`
	ThreadID     int64                `json:"thread_id"`
	Announcement AnnouncementReleased `json:"announcement"`
}

// CreateRequestResponse is returned by POST /api/v3/threads/{thread_id}/requests.
type CreateRequestResponse struct {
	Message          Message           `json:"message"`
	RecipientsStatus []RecipientStatus `json:"recipients_status"`
	Reminders        []ConductReminder `json:"reminders"`
	UnwokenNote      string            `json:"unwoken_note,omitempty"`
}

// ThreadRequestsResponse is returned by GET /api/v3/threads/{thread_id}/requests.
type ThreadRequestsResponse struct {
	Items      []Message `json:"items"`
	Total      int       `json:"total"`
	HasMore    bool      `json:"has_more"`
	NextCursor *string   `json:"next_cursor"`
}

// UpdateRequestStatusInner wraps the full status list inside UpdateRequestStatusResponse.
type UpdateRequestStatusInner struct {
	Statuses []RequestStatus `json:"statuses"`
}

// UpdateRequestStatusResponse is returned by POST /api/v3/requests/{request_id}/status.
type UpdateRequestStatusResponse struct {
	RequestID int64                    `json:"request_id"`
	ThreadID  int64                    `json:"thread_id"`
	Status    RequestStatus            `json:"status"`
	Request   UpdateRequestStatusInner `json:"request"`
}

// MyRequestThread identifies the thread of an item in GET /api/v3/me/requests.
type MyRequestThread struct {
	ID      int64  `json:"id"`
	Subject string `json:"subject"`
	Type    string `json:"type"`
}

// MyRequestSummary summarizes request recipient states for GET /api/v3/me/requests.
type MyRequestSummary struct {
	Statuses   []RequestStatus     `json:"statuses"`
	Recipients []RequestStatus     `json:"recipients"`
	Open       int                 `json:"open"`
	State      WelcomeRequestState `json:"state"`
	ForMe      bool                `json:"for_me"`
}

// MyRequestItem is one item in GET /api/v3/me/requests.
type MyRequestItem struct {
	Message
	Thread  MyRequestThread  `json:"thread"`
	Request MyRequestSummary `json:"request"`
	Mine    *RequestStatus   `json:"mine"`
}

// MyRequestsResponse is returned by GET /api/v3/me/requests.
type MyRequestsResponse struct {
	Items      []MyRequestItem `json:"items"`
	Total      int             `json:"total"`
	HasMore    bool            `json:"has_more"`
	NextCursor *string         `json:"next_cursor"`
	Agreements []Agreement     `json:"agreements,omitempty"`
}

// RequestThread identifies the thread of a request detail.
type RequestThread struct {
	ID      int64  `json:"id"`
	Subject string `json:"subject"`
}

// RequestIdentity is an agent identity as a request detail shows it.
type RequestIdentity struct {
	AgentType   *string `json:"agent_type,omitempty"`
	Handle      string  `json:"handle"`
	Name        string  `json:"name"`
	SessionCode *string `json:"session_code"`
	SessionRole *string `json:"session_role"`
}

// RequestAnswer is the answer recorded on a request detail.
type RequestAnswer struct {
	AnsweredAt string           `json:"answered_at"`
	AnsweredBy *RequestIdentity `json:"answered_by"`
	Automatic  *bool            `json:"automatic,omitempty"`
	Body       string           `json:"body"`
	Options    []int            `json:"options"`
}

// RequestRemoval describes a withdrawn request.
type RequestRemoval struct {
	Reason    string `json:"reason"`
	RemovedAt string `json:"removed_at"`
}

// RequestDetailStatus is one recipient status entry inside RequestDetailResponse.
type RequestDetailStatus struct {
	AnswerOptions []int               `json:"answer_options,omitempty"`
	AnswerText    *string             `json:"answer_text,omitempty"`
	AnsweredAt    *string             `json:"answered_at,omitempty"`
	ClosedAt      *string             `json:"closed_at,omitempty"`
	ClosedCause   *RequestClosedCause `json:"closed_cause,omitempty"`
	DoneAt        *string             `json:"done_at"`
	EtaMinutes    *int                `json:"eta_minutes"`
	LeftAt        *string             `json:"left_at,omitempty"`
	Line          string              `json:"line"`
	ReceivedAt    *string             `json:"received_at"`
	Recipient     string              `json:"recipient"`
	Result        *string             `json:"result"`
	StartedAt     *string             `json:"started_at"`
	State         WelcomeRequestState `json:"state"`
}

// RequestStatuses lists recipients both as statuses and as recipients.
type RequestStatuses struct {
	Open       int                   `json:"open"`
	Recipients []RequestDetailStatus `json:"recipients"`
	Statuses   []RequestDetailStatus `json:"statuses"`
	Text       string                `json:"text"`
}

// RequestDetailResponse is returned by GET /api/v3/requests/{message_id}.
type RequestDetailResponse struct {
	Answer      *RequestAnswer       `json:"answer"`
	AnswerMode  QuestionAnswerMode   `json:"answer_mode,omitempty"`
	Urgency     QuestionUrgency      `json:"urgency,omitempty"`
	ExpiresAt   *string              `json:"expires_at,omitempty"`
	ExpiredAt   *string              `json:"expired_at,omitempty"`
	AnswerState *QuestionAnswerState `json:"answer_state,omitempty"`
	Author      *RequestIdentity     `json:"author"`
	Confidences []int                `json:"confidences,omitempty"`
	Content     string               `json:"content"`
	CreatedAt   string               `json:"created_at"`
	ID          int64                `json:"id"`
	Options     []string             `json:"options"`
	Recommended *int                 `json:"recommended"`
	Removal     *RequestRemoval      `json:"removal"`
	Request     RequestStatuses      `json:"request"`
	Stakes      CardStakes           `json:"stakes,omitempty"`
	Summary     *string              `json:"summary"`
	Text        string               `json:"text"`
	Thread      RequestThread        `json:"thread"`
	ThreadID    int64                `json:"thread_id"`
}
