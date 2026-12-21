package content

import (
	"context"
	"time"
)

// InsertAttachmentBlockParams carries the column values for a newly
// deposited attachment block.
type InsertAttachmentBlockParams struct {
	DeckID         int64
	OriginThreadID int64
	Position       int
	Round          int
	AttachmentID   int64
	Caption        *string
	Status         *string
	AgentID        int64
	SessionID      *int64
	Now            time.Time
	StoredChoices  []byte
	Beside         bool
	PanelID        *int64
}

// InsertAttachmentBlockVersionParams carries the column values for the initial
// block_versions row of a deposited attachment block.
type InsertAttachmentBlockVersionParams struct {
	BlockID      int64
	Round        int
	AttachmentID int64
	Caption      *string
	Position     int
	Status       *string
	AgentID      int64
	SessionID    *int64
	Now          time.Time
}

// DeckSectionInsertRepository persists deck section block insertions within a
// caller transaction.
type DeckSectionInsertRepository interface {
	LockDeckAttachmentForSection(ctx context.Context, deckID, threadID int64) (LockedBlockDeck, error)
	GetDeckMaxBlockPosition(ctx context.Context, deckID int64) (int, error)
	GetDeckPanelMaxPositionAfter(ctx context.Context, deckID, afterBlockID int64) (int, error)
	ShiftDeckBlocksForSection(ctx context.Context, deckID int64, fromPosition int) error
	InsertSectionBlock(ctx context.Context, deckID, originThreadID int64, pos int, content string, humanAgentID int64, now time.Time) (int64, error)
	InsertSectionBlockVersion(ctx context.Context, blockID int64, content string, pos int, humanAgentID int64, now time.Time) error
}

// DeckFileInsertRepository persists deposited file block insertions within a
// caller transaction.
type DeckFileInsertRepository interface {
	LockDeckAttachmentForFile(ctx context.Context, deckID, threadID int64) (LockedBlockDeck, error)
	LockDeckForFile(ctx context.Context, deckID int64) (string, int, error)
	AdvanceDeckRoundForFile(ctx context.Context, deckID int64, round int) error
	ShiftDeckBlocksForFile(ctx context.Context, deckID int64, fromPosition int) error
	InsertAttachmentBlock(ctx context.Context, in InsertAttachmentBlockParams) (int64, error)
	InsertAttachmentBlockVersion(ctx context.Context, in InsertAttachmentBlockVersionParams) error
}
