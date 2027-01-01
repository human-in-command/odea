package content

import (
	"encoding/json"

	"odea/server/internal/adapters/httpapi/httpx"
)

type openBody struct {
	Title    string            `json:"title" api:"required,min=1"`
	Nature   string            `json:"nature" api:"hidden"`
	Audience string            `json:"audience" api:"null"`
	State    string            `json:"state" api:"null,enum=draft|ready"`
	Choices  []json.RawMessage `json:"choices" api:"hidden"`
	Display  string            `json:"display" api:"null"`
	Pinned   bool              `json:"pinned" api:"default=false"`
	Question *string           `json:"question" api:"null,max=120"`
}

type depositBody struct {
	Title    string `json:"title" api:"required,min=1"`
	Content  string `json:"content" api:"required,min=1"`
	Audience string `json:"audience" api:"null"`
	Display  string `json:"display" api:"null"`
	Pinned   bool   `json:"pinned" api:"default=false"`
}

type versionBody struct {
	Title   *string `json:"title" api:"min=1"`
	Content string  `json:"content" api:"required,min=1"`
	Pinned  *bool   `json:"pinned"`
}

type deckPatchBody struct {
	_        struct{} `api:"name=DeckPatchIn,optional"`
	Question *string  `json:"question" api:"required,null,max=120"`
}

type deckReadyBody struct {
	_            struct{} `api:"name=DeckReadyIn,optional"`
	Withdraw     bool     `json:"withdraw" api:"default=false"`
	CheckWriting bool     `json:"check_writing" api:"default=false"`
	Confirm      bool     `json:"confirm" api:"default=false"`
}

type detachDeckBody struct {
	_              struct{} `api:"name=DetachDeckIn,optional"`
	TargetThreadID *int64   `json:"target_thread_id" api:"min=1.0"`
}

type attachDeckBody struct {
	_ struct{} `api:"optional,plain"`
	// Optional alternate target thread ID when resolving document_id from thread_id.
	TargetThreadID *int64 `json:"target_thread_id"`
	// Attachment access mode (defaults to edit).
	AccessMode string `json:"access_mode" api:"enum=edit|read"`
	// Shorthand for access_mode="read" when access_mode is omitted.
	ReadOnly bool `json:"readonly"`
	// Explicitly confirm keeping an agents-only document as audience="agents" when attaching into a thread with a human participant.
	Confirm bool `json:"confirm"`
	// Pass "human" to atomically promote an agents-only document to audience="human" during attach.
	Audience string `json:"audience" api:"enum=human"`
}

type deckAccessModeBody struct {
	_          struct{} `api:"name=DeckAccessModeIn,optional"`
	AccessMode string   `json:"access_mode" api:"enum=edit|read"`
	ReadOnly   *bool    `json:"readonly" api:"hidden"`
}

type doneBody struct {
	_    struct{} `api:"nullable,optional"`
	Done bool     `json:"done" api:"default=false"`
}

type uiDoneBody struct {
	_    struct{} `api:"nullable"`
	Done bool     `json:"done" api:"default=false"`
}

type recipientBody struct {
	Audience string `json:"audience" api:"null"`
}

type feedbackBody struct {
	Action        string `json:"action" api:"required,enum=send|validate"`
	SinceRemarkID *int64 `json:"since_remark_id" api:"min=0.0"`
}

type sectionBody struct {
	Content string `json:"content" api:"required,min=1"`
	After   *int64 `json:"after" api:"min=0.0"`
}

type verdictsBody struct {
	_        struct{} `api:"inline"`
	Verdicts []struct {
		BlockID int64   `json:"block_id" api:"required"`
		Status  *string `json:"status" api:"required"`
		Version int     `json:"version" api:"required"`
	} `json:"verdicts" api:"required,min=1,max=200"`
}

// blockRemarkBody and deckRemarkBody share one documented body per surface.
type blockRemarkBody struct {
	_             struct{}        `api:"name=RemarkBody"`
	Body          string          `json:"body" api:"required,min=1"`
	Anchor        json.RawMessage `json:"anchor" api:"null,type=@anchorBody,title=-"`
	AnchorVersion *int            `json:"anchor_version" api:"hidden"`
	ReplyTo       *int64          `json:"reply_to" api:"hidden"`
	ReplyRef      *int64          `json:"reply_ref" api:"min=1.0"`
}

type uiBlockRemarkBody struct {
	_             struct{}        `api:"name=RemarkUiBody"`
	Body          string          `json:"body" api:"required,min=1"`
	Anchor        json.RawMessage `json:"anchor" api:"null,type=@anchorBody,title=-"`
	AnchorVersion *int            `json:"anchor_version" api:"hidden"`
	ReplyRef      *int64          `json:"reply_ref" api:"min=1.0"`
}

type deckRemarkBody struct {
	_    struct{}    `api:"name=RemarkBody"`
	Body string      `json:"body" api:"required,min=1"`
	Text string      `json:"text" api:"hidden"`
	_    *anchorBody `api:"unread,name=anchor,title=-"`
	_    *int64      `api:"unread,name=reply_ref,min=1.0"`
}

type uiDeckRemarkBody struct {
	_    struct{} `api:"name=DeckRemarkUiBody"`
	Body string   `json:"body" api:"required,min=1"`
}

// entrustSecretBody is the request that entrusts a secret. The secret itself is stored
// encrypted; its note and label are texts.
type entrustSecretBody struct {
	_                   struct{}         `api:"optional"`
	Secret              httpx.SealedText `json:"secret" api:"hidden"`
	Value               httpx.SealedText `json:"value"`
	Note                string           `json:"note" api:"null"`
	Label               string           `json:"label"`
	ForHuman            bool             `json:"for_human"`
	RecipientSessionIDs []int64          `json:"recipient_session_ids"`
	TTLSeconds          int              `json:"ttl_seconds"`
	TTLS                int              `json:"ttl_s" api:"hidden"`
	TTLMinutes          int              `json:"ttl_minutes"`
}

type uiEntrustSecretBody struct {
	_                   struct{}         `api:"name=UiSecretBody"`
	Value               httpx.SealedText `json:"value" api:"required"`
	Note                string           `json:"note" api:"null"`
	Label               string           `json:"label" api:"hidden"`
	RecipientSessionIDs []int64          `json:"recipient_session_ids" api:"hidden"`
	TTLMinutes          int              `json:"ttl_minutes" api:"hidden"`
}
