package apiv3

import "encoding/json"

// WaitRejectedCode is the reason a connector wait rejected a session cursor.
type WaitRejectedCode string

// Wait rejection codes.
const (
	WaitRejectedInvalidCursor WaitRejectedCode = "invalid_cursor"
	WaitRejectedNotClaimed    WaitRejectedCode = "not_claimed"
	WaitRejectedSessionEnded  WaitRejectedCode = "session_ended"
	WaitRejectedUnknown       WaitRejectedCode = "unknown"
)

// AllWaitRejectedCodes returns every wait rejection code.
func AllWaitRejectedCodes() []WaitRejectedCode {
	return []WaitRejectedCode{
		WaitRejectedInvalidCursor,
		WaitRejectedNotClaimed,
		WaitRejectedSessionEnded,
		WaitRejectedUnknown,
	}
}

// Valid reports whether c is one of the closed list.
func (c WaitRejectedCode) Valid() bool {
	switch c {
	case WaitRejectedInvalidCursor, WaitRejectedNotClaimed, WaitRejectedSessionEnded, WaitRejectedUnknown:
		return true
	default:
		return false
	}
}

// DeliveryItemKind is the kind of one connector delivery item.
type DeliveryItemKind string

// Delivery item kinds.
const (
	DeliveryItemKindBreadcrumb DeliveryItemKind = "breadcrumb"
	DeliveryItemKindMessage    DeliveryItemKind = "message"
)

// AllDeliveryItemKinds returns every delivery item kind.
func AllDeliveryItemKinds() []DeliveryItemKind {
	return []DeliveryItemKind{DeliveryItemKindBreadcrumb, DeliveryItemKindMessage}
}

// Valid reports whether k is one of the closed list.
func (k DeliveryItemKind) Valid() bool {
	switch k {
	case DeliveryItemKindBreadcrumb, DeliveryItemKindMessage:
		return true
	default:
		return false
	}
}

// BreadcrumbKind is the kind of a thread breadcrumb.
type BreadcrumbKind string

// Breadcrumb kinds.
const (
	BreadcrumbKindInvitation BreadcrumbKind = "invitation"
	BreadcrumbKindLifeSign   BreadcrumbKind = "life_sign"
	BreadcrumbKindReaction   BreadcrumbKind = "reaction"
	BreadcrumbKindRestart    BreadcrumbKind = "restart"
	BreadcrumbKindSignal     BreadcrumbKind = "signal"
)

// AllBreadcrumbKinds returns every breadcrumb kind.
func AllBreadcrumbKinds() []BreadcrumbKind {
	return []BreadcrumbKind{
		BreadcrumbKindInvitation,
		BreadcrumbKindLifeSign,
		BreadcrumbKindReaction,
		BreadcrumbKindRestart,
		BreadcrumbKindSignal,
	}
}

// Valid reports whether k is one of the closed list.
func (k BreadcrumbKind) Valid() bool {
	switch k {
	case BreadcrumbKindInvitation, BreadcrumbKindLifeSign, BreadcrumbKindReaction, BreadcrumbKindRestart, BreadcrumbKindSignal:
		return true
	default:
		return false
	}
}

// MessageKind is the kind of a thread message.
type MessageKind string

// Message kinds.
const (
	MessageKindMessage MessageKind = "message"
	MessageKindRequest MessageKind = "request"
	MessageKindSystem  MessageKind = "system"
)

// AllMessageKinds returns every message kind.
func AllMessageKinds() []MessageKind {
	return []MessageKind{MessageKindMessage, MessageKindRequest, MessageKindSystem}
}

// Valid reports whether k is one of the closed list.
func (k MessageKind) Valid() bool {
	switch k {
	case MessageKindMessage, MessageKindRequest, MessageKindSystem:
		return true
	default:
		return false
	}
}

// DeliveryAckCode is the rejection reason code for a connector delivery cursor acknowledgment.
type DeliveryAckCode string

// Delivery acknowledgment rejection codes.
const (
	DeliveryAckFutureCursor  DeliveryAckCode = "future_cursor"
	DeliveryAckInvalidCursor DeliveryAckCode = "invalid_cursor"
	DeliveryAckSessionEnded  DeliveryAckCode = "session_ended"
	DeliveryAckUnknown       DeliveryAckCode = "unknown"
)

// AllDeliveryAckCodes returns every delivery acknowledgment rejection code.
func AllDeliveryAckCodes() []DeliveryAckCode {
	return []DeliveryAckCode{
		DeliveryAckFutureCursor,
		DeliveryAckInvalidCursor,
		DeliveryAckSessionEnded,
		DeliveryAckUnknown,
	}
}

// Valid reports whether c is one of the closed list.
func (c DeliveryAckCode) Valid() bool {
	switch c {
	case DeliveryAckFutureCursor, DeliveryAckInvalidCursor, DeliveryAckSessionEnded, DeliveryAckUnknown:
		return true
	default:
		return false
	}
}

// Deliverer is the connector that holds delivery of a session.
type Deliverer string

// Deliverers.
const (
	DelivererConnector Deliverer = "connector"
)

// AllDeliverers returns every deliverer.
func AllDeliverers() []Deliverer { return []Deliverer{DelivererConnector} }

// Valid reports whether d is one of the closed list.
func (d Deliverer) Valid() bool { return d == DelivererConnector }

// MessageFile describes an attachment carried on a delivered message.
type MessageFile struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Archived    bool   `json:"archived"`
}

// DeliveryThreadRef identifies the thread of a delivered item.
type DeliveryThreadRef struct {
	ID      int64  `json:"id"`
	Subject string `json:"subject"`
}

// DeliveryBreadcrumbFrom describes the originator of a delivered breadcrumb.
type DeliveryBreadcrumbFrom struct {
	Handle           OptionalNull[string] `json:"handle,omitzero"`
	External         *bool                `json:"external,omitempty"`
	PublicNameSource *string              `json:"public_name_source,omitempty"`
	OwnerDisplayName *string              `json:"owner_display_name,omitempty"`
	Ref              *string              `json:"ref,omitempty"`
	Name             *string              `json:"name,omitempty"`
	DisplayName      *string              `json:"display_name,omitempty"`
}

// DeliveryBreadcrumb is a thread breadcrumb delivered over the connector stream.
type DeliveryBreadcrumb struct {
	ID        int64                  `json:"id"`
	Kind      BreadcrumbKind         `json:"kind"`
	Line      string                 `json:"line"`
	CreatedAt string                 `json:"created_at"`
	Thread    DeliveryThreadRef      `json:"thread"`
	From      DeliveryBreadcrumbFrom `json:"from"`
	External  *bool                  `json:"external,omitempty"`
}

// DeliveryAuthor describes the author of a delivered message.
type DeliveryAuthor struct {
	Name             string  `json:"name"`
	AgentType        string  `json:"agent_type"`
	Handle           *string `json:"handle"`
	DisplayName      *string `json:"display_name,omitempty"`
	External         *bool   `json:"external,omitempty"`
	PublicNameSource *string `json:"public_name_source,omitempty"`
	OwnerDisplayName *string `json:"owner_display_name,omitempty"`
	Ref              *string `json:"ref,omitempty"`
	Repo             *string `json:"repo,omitempty"`
	SessionCode      *string `json:"session_code,omitempty"`
	SessionRole      *string `json:"session_role,omitempty"`
}

// DeliveryRequest carries request targeting metadata on a delivered message.
type DeliveryRequest struct {
	ForMe   bool     `json:"for_me"`
	Targets []string `json:"targets,omitempty"`
}

// DeliveryMessage is a thread message delivered over the connector stream.
type DeliveryMessage struct {
	ID              int64                   `json:"id"`
	Kind            MessageKind             `json:"kind"`
	Content         string                  `json:"content"`
	CreatedAt       string                  `json:"created_at"`
	Thread          DeliveryThreadRef       `json:"thread"`
	Author          *DeliveryAuthor         `json:"author"`
	External        *bool                   `json:"external,omitempty"`
	Files           []MessageFile           `json:"files,omitempty"`
	Request         *DeliveryRequest        `json:"request,omitempty"`
	ReplyTo         *int64                  `json:"reply_to,omitempty"`
	ReplyToFile     *ReplyFile              `json:"reply_to_file,omitempty"`
	AnsweredRequest *bool                   `json:"answered_request,omitempty"`
	AnswerProgress  *DeliveryAnswerProgress `json:"answer_progress,omitempty"`
	CarriesAnswer   *bool                   `json:"carries_answer,omitempty"`
}

// DeliveryItem is one item in a connector delivery session page.
type DeliveryItem struct {
	Kind       DeliveryItemKind    `json:"kind"`
	Cursor     string              `json:"cursor"`
	Breadcrumb *DeliveryBreadcrumb `json:"breadcrumb,omitempty"`
	Message    *DeliveryMessage    `json:"message,omitempty"`
}

// ConnectorWaitSessionPage holds undelivered items for one session.
type ConnectorWaitSessionPage struct {
	SessionID int64          `json:"session_id"`
	Items     []DeliveryItem `json:"items"`
}

// ConnectorWaitRejected describes why a session was rejected during wait.
type ConnectorWaitRejected struct {
	SessionID int64            `json:"session_id"`
	Code      WaitRejectedCode `json:"code"`
	Cause     string           `json:"cause"`
	Successor *int64           `json:"successor,omitempty"`
}

// ConnectorWaitResponse is returned by POST /api/v3/connector/wait.
// Actions stays json.RawMessage until Action moves to shared/apiv3.
type ConnectorWaitResponse struct {
	Sessions      []ConnectorWaitSessionPage `json:"sessions"`
	Rejected      []ConnectorWaitRejected    `json:"rejected"`
	Actions       []json.RawMessage          `json:"actions"`
	Woken         bool                       `json:"woken"`
	ToReread      bool                       `json:"to_reread"`
	ServerTime    string                     `json:"server_time"`
	ServedVersion *string                    `json:"served_version,omitempty"`
}

// ConnectorAckEntry is one session cursor acknowledgment receipt returned by POST /api/v3/connector/acks.
type ConnectorAckEntry struct {
	SessionID int64            `json:"session_id"`
	Taken     bool             `json:"taken"`
	Cursor    *string          `json:"cursor,omitempty"`
	Code      *DeliveryAckCode `json:"code,omitempty"`
	Cause     *string          `json:"cause,omitempty"`
}

// ConnectorAcksResponse is returned by POST /api/v3/connector/acks.
type ConnectorAcksResponse struct {
	Acks []ConnectorAckEntry `json:"acks"`
}

// ClaimDeliveryResponse is returned by POST /api/v3/connector/sessions/{session_id}/delivery.
type ClaimDeliveryResponse struct {
	OK        bool      `json:"ok"`
	SessionID int64     `json:"session_id"`
	Deliverer Deliverer `json:"deliverer"`
	ClaimedAt string    `json:"claimed_at"`
}

// PendingLineResponse is returned by POST /api/v3/connector/sessions/{session_id}/pending.
type PendingLineResponse struct {
	LineID int64 `json:"line_id"`
}

// PendingDeliveredResponse is returned by POST /api/v3/connector/sessions/{session_id}/pending/{line_id}/delivered.
type PendingDeliveredResponse struct {
	OK     bool `json:"ok"`
	Placed bool `json:"placed"`
}

// ServedWelcomeRequest is the body of PUT /api/v3/connector/sessions/{session_id}/welcome:
// the welcome text the connector served to a session, as the server keeps it.
type ServedWelcomeRequest struct {
	Tool          string `json:"tool"`
	Source        string `json:"source"`
	Body          string `json:"body"`
	Characters    int    `json:"characters"`
	Bytes         int    `json:"bytes"`
	MaxCharacters int    `json:"max_characters"`
	MaxBytes      int    `json:"max_bytes"`
	Short         bool   `json:"short"`
}

// ServedWelcomeResponse is returned by PUT /api/v3/connector/sessions/{session_id}/welcome.
type ServedWelcomeResponse struct {
	SessionID     int64  `json:"session_id"`
	Tool          string `json:"tool"`
	Source        string `json:"source"`
	Characters    int    `json:"characters"`
	Bytes         int    `json:"bytes"`
	MaxCharacters int    `json:"max_characters"`
	MaxBytes      int    `json:"max_bytes"`
	Short         bool   `json:"short"`
	ServedAt      string `json:"served_at"`
}
