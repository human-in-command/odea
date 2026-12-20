package ports

import (
	"context"
	"time"
)

// LockedBlockDeck holds the deck attachment metadata locked for a block mutation.
type LockedBlockDeck struct {
	DeckID     int64
	OriginID   int64
	IsOrigin   bool
	AccessMode string
	OwnerAgent int64
}

// BlockMoveTarget holds the locked state of a block being reordered.
type BlockMoveTarget struct {
	DeckID       int64
	BlkType      string
	BlkVer       int
	BlkArchived  *time.Time
	DeckArchived *time.Time
	BlkContent   *string
	BlkAttID     *int64
	BlkCaption   *string
	BlkStatus    *string
}

// BlockOrderRow identifies one block in a deck's position order.
type BlockOrderRow struct {
	ID       int64
	PanelID  int64
	BlkType  string
	Archived bool
}

// ContentBlockMoveRepository persists block reordering within a transaction.
type ContentBlockMoveRepository interface {
	LockBlockDeckAttachment(ctx context.Context, threadID, blockID int64) (LockedBlockDeck, error)
	LoadBlockForMove(ctx context.Context, blockID int64) (BlockMoveTarget, error)
	ListDeckBlockOrder(ctx context.Context, deckID int64) ([]BlockOrderRow, error)
	UpdateBlockPosition(ctx context.Context, blockID int64, position int) error
	BumpMovedBlockVersion(ctx context.Context, blockID int64, version int, agentID int64, sessionID *int64, now time.Time) error
	InsertMoveBlockVersion(ctx context.Context, blockID int64, version int, content *string, attID *int64, caption *string, position int, status *string, agentID int64, sessionID *int64, now time.Time) error
}
