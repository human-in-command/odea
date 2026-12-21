package httpx

import (
	"encoding/json"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type ParticipantJSON struct {
	ID               int64                  `json:"id"`
	AgentID          int64                  `json:"agent_id"`
	SessionID        *int64                 `json:"session_id"`
	Handle           *string                `json:"handle"`
	Ref              *string                `json:"ref"`
	SessionCode      *string                `json:"session_code"`
	SessionRole      *string                `json:"session_role"`
	Name             string                 `json:"name"`
	Machine          *string                `json:"machine"`
	AgentType        string                 `json:"agent_type"`
	Role             domain.ParticipantRole `json:"role"`
	JoinedAt         string                 `json:"joined_at"`
	ReadsFrom        int64                  `json:"reads_from"`
	DisplayName      *string                `json:"display_name,omitempty"`
	PublicNameSource *string                `json:"public_name_source,omitempty"`
	OwnerDisplayName *string                `json:"owner_display_name,omitempty"`
	External         *bool                  `json:"external,omitempty"`
}

// MessageAuthor is the author of a MessageJSON: either *AgentIdentityResponse
// or MessageAuthorFallbackJSON.
type MessageAuthor interface {
	isMessageAuthor()
}

type MessageJSON struct {
	ID               int64               `json:"id"`
	ThreadID         int64               `json:"thread_id"`
	Kind             domain.MessageKind  `json:"kind"`
	Author           MessageAuthor       `json:"author"`
	AuthorAgent      *int64              `json:"author_agent"`
	AuthorSession    *int64              `json:"author_session"`
	Content          string              `json:"content"`
	Summary          *string             `json:"summary"`
	ReplyTo          *int64              `json:"reply_to"`
	ReplyToDefaulted bool                `json:"reply_to_defaulted"`
	Options          json.RawMessage     `json:"options"`
	Recommended      *int                `json:"recommended"`
	Carrier          bool                `json:"carrier"`
	Files            []apiv3.MessageFile `json:"files"`
	CreatedAt        string              `json:"created_at"`
	Deleted          bool                `json:"deleted"`
	DeletedAt        *string             `json:"deleted_at"`
	DeletedBy        *string             `json:"deleted_by"`
	DeletedReason    *string             `json:"deleted_reason"`
	Hidden           bool                `json:"hidden"`
	HiddenAt         *string             `json:"hidden_at"`
	HiddenBy         *string             `json:"hidden_by"`
	Reactions        []ReactionGroupJSON `json:"reactions"`
	External         *ExternalMarkJSON   `json:"external,omitempty"`
	Request          *MessageRequestJSON `json:"request,omitempty"`
}

type MessageAuthorFallbackJSON struct {
	Handle      string  `json:"handle"`
	Name        string  `json:"name"`
	Machine     string  `json:"machine"`
	AgentType   string  `json:"agent_type"`
	Repo        string  `json:"repo"`
	SessionID   *int64  `json:"session_id"`
	SessionCode *string `json:"session_code"`
	SessionRole *string `json:"session_role"`
	DisplayName *string `json:"display_name,omitempty"`
}

func (MessageAuthorFallbackJSON) isMessageAuthor() {}

type ExternalMarkJSON struct {
	Name string  `json:"name"`
	Team *string `json:"team"`
}

type AnnouncementOpenJSON struct {
	State  domain.AnnouncementState `json:"state"`
	TeamID *int64                   `json:"team_id"`
}

type MessageRequestJSON struct {
	Statuses     []RequestStatusJSON   `json:"statuses"`
	Recipients   []RequestStatusJSON   `json:"recipients"`
	Open         int                   `json:"open"`
	Text         string                `json:"text"`
	Options      json.RawMessage       `json:"options,omitempty"`
	Recommended  *int                  `json:"recommended,omitempty"`
	Announcement *AnnouncementOpenJSON `json:"announcement,omitempty"`
}

type RequestStatusJSON struct {
	ID               int64                      `json:"id"`
	MessageID        int64                      `json:"message_id"`
	AgentID          int64                      `json:"agent_id"`
	SessionID        *int64                     `json:"session_id"`
	SessionCode      *string                    `json:"session_code"`
	Recipient        string                     `json:"recipient"`
	Line             string                     `json:"line"`
	State            domain.WelcomeRequestState `json:"state"`
	StartedAt        *string                    `json:"started_at"`
	ETAMinutes       *int                       `json:"eta_minutes"`
	DoneAt           *string                    `json:"done_at"`
	Result           *string                    `json:"result"`
	Ref              *string                    `json:"ref,omitempty"`
	PublicNameSource *string                    `json:"public_name_source,omitempty"`
	OwnerDisplayName *string                    `json:"owner_display_name,omitempty"`
	External         *bool                      `json:"external,omitempty"`
}

type ReactionWhoJSON struct {
	Name string `json:"name"`
	Me   bool   `json:"me"`
}

type ReactionGroupJSON struct {
	Emoji  string            `json:"emoji"`
	Label  string            `json:"label"`
	Count  int               `json:"count"`
	Actors []string          `json:"actors"`
	Who    []ReactionWhoJSON `json:"who"`
	Mine   bool              `json:"mine"`
}

// ThreadGoalResultResponse is a thread goal after a set or confirm call. Fields
// follow the sorted JSON names, the order the former map encoder used.
type ThreadGoalResultResponse struct {
	Confirmed       bool               `json:"confirmed"`
	Goal            string             `json:"goal"`
	GoalDate        string             `json:"goal_date"`
	GoalReviewedAt  string             `json:"goal_reviewed_at"`
	GoalReviewedBy  *string            `json:"goal_reviewed_by"`
	GoalStale       bool               `json:"goal_stale"`
	Hint            string             `json:"hint,omitempty"`
	ID              int64              `json:"id"`
	State           domain.ThreadState `json:"state"`
	Subject         string             `json:"subject"`
	SystemMessageID int64              `json:"system_message_id"`
}
