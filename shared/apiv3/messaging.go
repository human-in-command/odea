package apiv3

import "encoding/json"

func (*AgentIdentity) isMessageAuthor() {}

// MessageAuthor is the author of a Message: either *AgentIdentity or
// MessageAuthorFallback.
type MessageAuthor interface {
	isMessageAuthor()
}

// MessageAuthorFallback is the minimal author object when no identity row was loaded.
type MessageAuthorFallback struct {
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

func (MessageAuthorFallback) isMessageAuthor() {}

// ExternalMark marks a message authored by an external agent or guest.
type ExternalMark struct {
	Name string  `json:"name"`
	Team *string `json:"team"`
}

// ReactionWho identifies an actor who reacted to a message.
type ReactionWho struct {
	Name string `json:"name"`
	Me   bool   `json:"me"`
}

// ReactionGroup is one emoji reaction group on a message.
type ReactionGroup struct {
	Emoji  string        `json:"emoji"`
	Label  string        `json:"label"`
	Count  int           `json:"count"`
	Actors []string      `json:"actors"`
	Who    []ReactionWho `json:"who"`
	Mine   bool          `json:"mine"`
}

// Message is the wire representation of a message returned by write, request, and deliver endpoints.
type Message struct {
	ID               int64           `json:"id"`
	ThreadID         int64           `json:"thread_id"`
	Kind             MessageKind     `json:"kind"`
	Author           MessageAuthor   `json:"author"`
	AuthorAgent      *int64          `json:"author_agent"`
	AuthorSession    *int64          `json:"author_session"`
	Content          string          `json:"content"`
	Summary          *string         `json:"summary"`
	ReplyTo          *int64          `json:"reply_to"`
	ReplyToDefaulted bool            `json:"reply_to_defaulted"`
	Confidences      []int           `json:"confidences,omitempty"`
	Options          json.RawMessage `json:"options"`
	Project          *int64          `json:"project,omitempty"`
	Recommended      *int            `json:"recommended"`
	Stakes           CardStakes      `json:"stakes,omitempty"`
	Carrier          bool            `json:"carrier"`
	Files            []MessageFile   `json:"files"`
	CreatedAt        string          `json:"created_at"`
	Deleted          bool            `json:"deleted"`
	DeletedAt        *string         `json:"deleted_at"`
	DeletedBy        *string         `json:"deleted_by"`
	DeletedReason    *string         `json:"deleted_reason"`
	Hidden           bool            `json:"hidden"`
	HiddenAt         *string         `json:"hidden_at"`
	HiddenBy         *string         `json:"hidden_by"`
	Reactions        []ReactionGroup `json:"reactions"`
	External         *ExternalMark   `json:"external,omitempty"`
	Request          *MessageRequest `json:"request,omitempty"`
}

// RecipientStatus describes a message recipient's delivery readiness.
type RecipientStatus struct {
	Handle            string       `json:"handle"`
	SessionCode       *string      `json:"session_code"`
	State             SessionState `json:"state"`
	Live              bool         `json:"live"`
	Line              string       `json:"line"`
	SessionsOpen      int          `json:"sessions_open"`
	SessionsListening int          `json:"sessions_listening"`
	LastSeenAt        *string      `json:"last_seen_at"`
}

// ConductReminder is a conduct reminder attached to a write or open response.
type ConductReminder struct {
	Rule string `json:"rule"`
	Line string `json:"line"`
}

// ReactionResult is returned by PUT, DELETE, and POST reaction endpoints.
type ReactionResult struct {
	ThreadID  int64           `json:"thread_id"`
	MessageID int64           `json:"message_id"`
	Emoji     string          `json:"emoji"`
	Label     string          `json:"label"`
	Set       bool            `json:"set"`
	Change    bool            `json:"change"`
	Changed   bool            `json:"changed"`
	Action    string          `json:"action"`
	Notified  bool            `json:"notified"`
	Reactions []ReactionGroup `json:"reactions"`
}

// MessageHiddenResponse is returned after a hide, unhide, or delete call.
type MessageHiddenResponse struct {
	Already    bool           `json:"already"`
	ArchivedAt *string        `json:"archived_at"`
	ArchivedBy *string        `json:"archived_by"`
	Author     *AgentIdentity `json:"author"`
	Content    string         `json:"content"`
	CreatedAt  string         `json:"created_at"`
	Deleted    bool           `json:"deleted"`
	Hidden     bool           `json:"hidden"`
	HiddenAt   *string        `json:"hidden_at"`
	HiddenBy   *string        `json:"hidden_by"`
	ID         int64          `json:"id"`
	Kind       MessageKind    `json:"kind"`
	ReplyTo    *int64         `json:"reply_to"`
	Summary    *string        `json:"summary"`
	ThreadID   int64          `json:"thread_id"`
}

type SessionRedirect struct {
	FromCode string `json:"from_code"`
	ToCode   string `json:"to_code"`
}

// PostMessageResponse is returned by POST /api/v3/threads/{thread_id}/messages.
type PostMessageResponse struct {
	Message             Message           `json:"message"`
	RecipientsStatus    []RecipientStatus `json:"recipients_status"`
	Reminders           []ConductReminder `json:"reminders"`
	PendingDelivery     []string          `json:"pending_delivery"`
	PendingDeliveryNote string            `json:"pending_delivery_note,omitempty"`
	UnwokenNote         string            `json:"unwoken_note,omitempty"`
	SessionRedirects    []SessionRedirect `json:"session_redirects,omitempty"`
}

// MessageEvidence is a command evidence block attached to a message.
type MessageEvidence struct {
	Command   string  `json:"command,omitempty"`
	ExitCode  *int    `json:"exit_code,omitempty"`
	Host      string  `json:"host,omitempty"`
	Output    *string `json:"output,omitempty"`
	RanAt     *string `json:"ran_at,omitempty"`
	Truncated *bool   `json:"truncated,omitempty"`
}

// MessageAttachment is the attachment metadata on a message page item.
type MessageAttachment struct {
	Archived bool   `json:"archived"`
	DeckID   *int64 `json:"deck_id,omitempty"`
	ID       int64  `json:"id"`
	InDeck   bool   `json:"in_deck"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Type     string `json:"type"`
}

// MessageDelivery is the delivery status of one of the operator's messages.
type MessageDelivery struct {
	Busy  bool `json:"busy"`
	Lu    bool `json:"lu"`
	Remis bool `json:"remis"`
}

// MessageExternal marks a message written by a foreign agent or a guest.
type MessageExternal struct {
	Name string  `json:"name"`
	Team *string `json:"team"`
}

// MessagePageRequest is the request section of a message page item.
type MessagePageRequest struct {
	Announcement    *Announcement        `json:"announcement,omitempty"`
	AnswerMode      QuestionAnswerMode   `json:"answer_mode,omitempty"`
	AnswerState     *QuestionAnswerState `json:"answer_state,omitempty"`
	Urgency         QuestionUrgency      `json:"urgency,omitempty"`
	ExpiresAt       *string              `json:"expires_at,omitempty"`
	ExpiredAt       *string              `json:"expired_at,omitempty"`
	Options         json.RawMessage      `json:"options,omitempty"`
	Recipients      []RequestStatus      `json:"recipients"`
	Recommended     *int                 `json:"recommended,omitempty"`
	Statuses        []RequestStatus      `json:"statuses"`
	StructureOrigin *StructureOrigin     `json:"structure_origin,omitempty"`
}

// MessagePageFile is one file of a message in a thread messages page.
type MessagePageFile struct {
	Archived    bool   `json:"archived"`
	ContentType string `json:"content_type"`
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	SizeBytes   int64  `json:"size_bytes"`
}

// ReplyFile is the file of the replied message that a reply answers, as the
// reader sees it: rank and total count the files of that message still there.
type ReplyFile struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Rank        int    `json:"rank"`
	Total       int    `json:"total"`
}

// MessagePageItem holds the shared message fields of GET /api/v3/threads/{thread_id}/messages.
type MessagePageItem struct {
	Attachment       *MessageAttachment  `json:"attachment,omitempty"`
	Author           *AgentIdentity      `json:"author"`
	Automatic        *bool               `json:"automatic,omitempty"`
	Carrier          bool                `json:"carrier"`
	Content          string              `json:"content"`
	CreatedAt        string              `json:"created_at"`
	Deleted          bool                `json:"deleted"`
	DeletedAt        *string             `json:"deleted_at"`
	DeletedBy        *string             `json:"deleted_by"`
	DeletedReason    *string             `json:"deleted_reason"`
	Delivery         *MessageDelivery    `json:"delivery,omitempty"`
	Display          MessageDisplay      `json:"display,omitempty"`
	Confidences      []int               `json:"confidences,omitempty"`
	Event            string              `json:"event,omitempty"`
	Evidence         []MessageEvidence   `json:"evidence"`
	External         *MessageExternal    `json:"external,omitempty"`
	Files            []MessagePageFile   `json:"files"`
	For              *AgentIdentity      `json:"for"`
	Hidden           bool                `json:"hidden"`
	HiddenAt         *string             `json:"hidden_at"`
	HiddenBy         *string             `json:"hidden_by"`
	ID               int64               `json:"id"`
	Kind             MessageKind         `json:"kind"`
	Options          json.RawMessage     `json:"options"`
	Project          *int64              `json:"project,omitempty"`
	Reactions        []ReactionGroup     `json:"reactions"`
	Recommended      *int                `json:"recommended"`
	RemovedAt        *string             `json:"removed_at"`
	ReplyTo          *int64              `json:"reply_to"`
	ReplyToDefaulted bool                `json:"reply_to_defaulted"`
	ReplyToFile      *ReplyFile          `json:"reply_to_file,omitempty"`
	Request          *MessagePageRequest `json:"request"`
	SecretLike       []string            `json:"secret_like"`
	Stakes           CardStakes          `json:"stakes,omitempty"`
	Summary          *string             `json:"summary"`
	ThreadID         int64               `json:"thread_id"`
	WithdrawnAt      *string             `json:"withdrawn_at"`
}

// MessagesPageResponse holds the shared fields of GET /api/v3/threads/{thread_id}/messages.
type MessagesPageResponse struct {
	Delivery     *map[string]MessageDelivery `json:"delivery,omitempty"`
	HasMore      bool                        `json:"has_more"`
	Items        []MessagePageItem           `json:"items"`
	NextCursor   *string                     `json:"next_cursor"`
	Reactions    map[string][]ReactionGroup  `json:"reactions"`
	ReadsFrom    int64                       `json:"reads_from"`
	ReceivedUpto *int64                      `json:"received_upto"`
	Total        int                         `json:"total"`
}

// DeliverTaskResponse is returned by POST /api/v3/sessions/me/deliver.
type DeliverTaskResponse struct {
	Status              TaskDeliveryStatus `json:"status"`
	ThreadID            int64              `json:"thread_id"`
	MessageID           int64              `json:"message_id"`
	Message             Message            `json:"message"`
	Termination         *Action            `json:"termination,omitempty"`
	TerminationActionID *int64             `json:"termination_action_id,omitempty"`
}
