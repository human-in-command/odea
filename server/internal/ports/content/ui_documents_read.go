package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// DeckInboxQueryRow holds a raw deck inbox row plus owner metadata needed to mask foreign agents.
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
	AnsweredRound       *int
	Round               int
	ReadyAt             *time.Time
	Question            *string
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
	ReviewedAt          *time.Time
	AnyThreadOpen       bool
	LastThreadClosedAt  *time.Time
}

// DeckToReviewBlockRow holds the minimal block and deck fields to evaluate pending human decisions.
type DeckToReviewBlockRow struct {
	DeckID          int64
	BlockType       string
	Status          *string
	ChoicesJSON     []byte
	DeckNature      string
	DeckChoicesJSON []byte
	Content         *string
}

// DeckNewsKind is the closed list of unread deck news categories.
type DeckNewsKind string

const (
	// DeckNewsAdd is an unread block addition.
	DeckNewsAdd DeckNewsKind = "add"
	// DeckNewsMod is an unread version edit of an existing block.
	DeckNewsMod DeckNewsKind = "mod"
	// DeckNewsRemark is an unread remark or reply.
	DeckNewsRemark DeckNewsKind = "rem"
)

// DeckNewsRef identifies an unread block addition, version edit, or remark for deck news aggregation.
type DeckNewsRef struct {
	Kind         DeckNewsKind
	BlockID      int64
	DeckID       int64
	ActorAgentID int64
	IsHuman      bool
}

// DeckPreviewBlockRow holds the minimal block and attachment fields to build deck previews.
type DeckPreviewBlockRow struct {
	DeckID                 int64
	BlockType              string
	Content                string
	AttachmentID           *int64
	AttachmentThreadID     int64
	AttachmentName         string
	AttachmentContentType  string
	AttachmentContentKeyID *string
}

// AttachmentDeckInfo identifies the parent deck of an attachment for UI listings.
type AttachmentDeckInfo struct {
	DeckID        int64
	DocumentTitle string
}

// UIDocumentsReadRepository loads read-side data for the UI documents inbox and previews.
type UIDocumentsReadRepository interface {
	ListHumanSelfAgentIDs(ctx context.Context, userID int64) (map[int64]struct{}, error)
	ListDeckInboxRows(ctx context.Context, userID int64, threadID *int64, onlyIDs []int64, scope domain.DeckInboxScope) ([]DeckInboxQueryRow, error)
	ListDeckToReviewBlocks(ctx context.Context, deckIDs []int64) ([]DeckToReviewBlockRow, error)
	ListDeckNewsRefs(ctx context.Context, userID int64, deckIDs []int64) ([]DeckNewsRef, error)
	ListDeckPreviewBlocks(ctx context.Context, deckIDs []int64) ([]DeckPreviewBlockRow, error)
	ListAttachmentParentDecks(ctx context.Context, attachmentIDs []int64) (map[int64]AttachmentDeckInfo, error)
}
