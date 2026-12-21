package httpx

import (
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// DeckChoiceResponse aliases apiv3.DeckChoice.
type DeckChoiceResponse = apiv3.DeckChoice

// BlockAttachmentResponse aliases apiv3.BlockAttachment.
type BlockAttachmentResponse = apiv3.BlockAttachment

// BlockPreviousVerdictResponse aliases apiv3.BlockPreviousVerdict.
type BlockPreviousVerdictResponse = apiv3.BlockPreviousVerdict

// RemarkResponse aliases apiv3.RemarkResponse.
type RemarkResponse = apiv3.RemarkResponse

// BlockResponse aliases apiv3.BlockResponse.
type BlockResponse = apiv3.BlockResponse

// DeckThreadLinkResponse aliases apiv3.DeckThreadLinkResponse.
type DeckThreadLinkResponse = apiv3.DeckThreadLinkResponse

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
