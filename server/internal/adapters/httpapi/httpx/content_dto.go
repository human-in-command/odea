package httpx

import (
	"encoding/json"
	"time"

	"odea/server/internal/domain"
)

// DeckChoiceResponse is one choice offered by a panel of the deck.
type DeckChoiceResponse struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Resume bool   `json:"resume"`
}

// BlockAttachmentResponse is the attachment object of a block. A block whose
// attachment row is gone keeps the id with a deleted placeholder.
type BlockAttachmentResponse struct {
	Deleted bool   `json:"deleted"`
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Type    string `json:"type"`
}

// BlockPreviousVerdictResponse is the verdict a superseded version carried,
// surfaced while the current version is still undecided.
type BlockPreviousVerdictResponse struct {
	// exception: previous verdict status is a deck-authored choice key (open list).
	Status  string `json:"status"`
	Version int    `json:"version"`
}

// RemarkResponse is the remark wire shape, on a deck and inside a block.
// anchor is the remark's own JSON, returned as stored (storedJSON).
// secret_like is always empty: remarks are not scanned for secrets.
type RemarkResponse struct {
	Anchor        json.RawMessage           `json:"anchor"`
	AnchorState   *domain.RemarkAnchorState `json:"anchor_state"`
	AnchorVersion *int                      `json:"anchor_version"`
	At            string                    `json:"at"`
	Author        ActorIdentityResponse     `json:"author"`
	Block         *int64                    `json:"block"`
	BlockID       *int64                    `json:"block_id"`
	Body          string                    `json:"body"`
	By            ActorIdentityResponse     `json:"by"`
	CreatedAt     string                    `json:"created_at"`
	ID            int64                     `json:"id"`
	ReplyTo       *int64                    `json:"reply_to"`
	ResolvedAt    *string                   `json:"resolved_at"`
	ResolvedBy    *string                   `json:"resolved_by"`
	Round         int                       `json:"round"`
	SecretLike    []string                  `json:"secret_like"`
}

// BlockResponse is the block wire shape, shared by the deck, the block
// handlers and the UI. Fields are declared in the order of their JSON names,
// which is the order encoding/json gave the former map (keys sorted).
// previous_content and previous_verdict are set afterwards by
// EnrichBlocksWithPreviousVerdicts, and only when a superseded version exists.
// secret_like is always empty: blocks are not scanned for secrets.
type BlockResponse struct {
	Archived        bool                          `json:"archived"`
	ArchivedAt      *string                       `json:"archived_at"`
	Attachment      *BlockAttachmentResponse      `json:"attachment"`
	Author          ActorIdentityResponse         `json:"author"`
	Beside          *bool                         `json:"beside"`
	Caption         *string                       `json:"caption"`
	Choices         []DeckChoiceResponse          `json:"choices"`
	Content         *string                       `json:"content"`
	CreatedAt       string                        `json:"created_at"`
	DeckID          int64                         `json:"deck_id"`
	Description     *string                       `json:"description"`
	DocumentID      int64                         `json:"document_id"`
	Heading         *string                       `json:"heading"`
	HeadingOnly     bool                          `json:"heading_only"`
	ID              int64                         `json:"id"`
	ModifiedAt      string                        `json:"modified_at"`
	ModifiedBy      ActorIdentityResponse         `json:"modified_by"`
	OpenProposals   []int64                       `json:"open_proposals"`
	Owner           ActorIdentityResponse         `json:"owner"`
	Panel           *int64                        `json:"panel"`
	Position        int                           `json:"position"`
	PreviousContent *string                       `json:"previous_content,omitempty"`
	PreviousVerdict *BlockPreviousVerdictResponse `json:"previous_verdict,omitempty"`
	Remarks         []RemarkResponse              `json:"remarks"`
	Round           int                           `json:"round"`
	SecretLike      []string                      `json:"secret_like"`
	Section         *int64                        `json:"section"`
	// exception: block status is a deck-authored choice key (open list), not a closed list.
	Status   *string          `json:"status"`
	ThreadID int64            `json:"thread_id"`
	Title    *string          `json:"title"`
	Type     domain.BlockType `json:"type"`
	Version  int              `json:"version"`
}

// DeckThreadLinkResponse is one thread the deck is attached to, besides its origin.
type DeckThreadLinkResponse struct {
	ThreadID      int64                 `json:"thread_id"`
	ThreadSubject string                `json:"thread_subject"`
	ThreadState   domain.ThreadState    `json:"thread_state"`
	IsOrigin      bool                  `json:"is_origin"`
	AccessMode    domain.DeckAccessMode `json:"access_mode"`
	Pinned        bool                  `json:"pinned"`
	PinnedAt      *string               `json:"pinned_at"`
	PinnedBy      *string               `json:"pinned_by"`
	AttachedAt    string                `json:"attached_at"`
}

// DeckThreadLinkToJSON converts a deck thread link to its wire DTO.
func DeckThreadLinkToJSON(l domain.DeckThreadLink) DeckThreadLinkResponse {
	mode, _ := domain.NormalizeDeckAccessMode(l.AccessMode)
	if mode == "" {
		mode = domain.DeckAccessModeEdit
	}
	return DeckThreadLinkResponse{
		ThreadID:      l.ThreadID,
		ThreadSubject: l.ThreadSubject,
		ThreadState:   domain.ThreadState(l.ThreadState),
		IsOrigin:      l.IsOrigin,
		AccessMode:    domain.DeckAccessMode(mode),
		Pinned:        l.PinnedAt != nil,
		PinnedAt:      OptionalTimeString(l.PinnedAt),
		PinnedBy:      OptionalString(l.PinnedBy),
		AttachedAt:    l.AttachedAt.UTC().Format(time.RFC3339Nano),
	}
}

// DeckThreadLinksToJSON converts non-origin deck thread links to wire DTOs.
func DeckThreadLinksToJSON(links []domain.DeckThreadLink) ([]DeckThreadLinkResponse, int) {
	out := make([]DeckThreadLinkResponse, 0)
	for _, l := range links {
		if l.IsOrigin {
			continue
		}
		out = append(out, DeckThreadLinkToJSON(l))
	}
	return out, len(out)
}

// DeckPreview summarizes preview image IDs and text excerpt for a deck list row.
type DeckPreview struct {
	PreviewAttachmentIDs []int64
	Excerpt              string
	HasImages            bool
	HasText              bool
	HasFiles             bool
}

// DeckInboxQueryRow holds a raw deck inbox row across content and ui HTTP adapters.
type DeckInboxQueryRow struct {
	ID                  int64
	ThreadID            int64
	ThreadSubject       string
	OriginThreadID      int64
	OriginThreadSubject string
	IsOrigin            bool
	AccessMode          string
	Title               string
	Nature              string
	Audience            string
	DeckState           string
	Round               int
	ReadyAt             *time.Time
	CreatedAt           time.Time
	ArchivedAt          *time.Time
	PinnedAt            *time.Time
	PinnedBy            *string
	OwnerAgent          int64
	ThreadState         string
	ThreadClosedAt      *time.Time
	Author              string
	AuthorRole          string
	SeenAt              *time.Time
	MaxBlockID          int64
	MaxRemarkID         int64
	MaxVersionID        int64
	OpenedAt            *time.Time
	FiledAt             *time.Time
	FiledComment        *string
	DismissedAt         *time.Time
	LiveBlocks          int
	VersionMax          int
	WaitingAgent        bool
	BlockUpdatedAt      *time.Time
	RemarkAt            *time.Time
	OwnerAgentType      string
	OwnerUserID         int64
	OwnerDisplayName    string
}

// DeckNewsCounts holds unread deck news counters across content and ui HTTP adapters.
type DeckNewsCounts struct {
	Added    int
	Modified int
	Remarks  int
	Replies  int
}

// ThreadMessageWakeupEvent is published on message_created wakeup channels.
// message_id is absent when no message ID is associated (messageID <= 0).
type ThreadMessageWakeupEvent struct {
	Kind      domain.MessageKind `json:"kind"`
	MessageID int64              `json:"message_id,omitempty"`
	ThreadID  int64              `json:"thread_id"`
}
