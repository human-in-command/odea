package content

import (
	"context"
	"time"
)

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

// Runs inside the caller's transaction.
type DeckSectionInsertRepository interface {
	LockDeckAttachmentForSection(ctx context.Context, deckID, threadID int64) (LockedBlockDeck, error)
	GetDeckMaxBlockPosition(ctx context.Context, deckID int64) (int, error)
	GetDeckPanelMaxPositionAfter(ctx context.Context, deckID, afterBlockID int64) (int, error)
	ShiftDeckBlocksForSection(ctx context.Context, deckID int64, fromPosition int) error
	InsertSectionBlock(ctx context.Context, deckID, originThreadID int64, pos int, content string, humanAgentID int64, now time.Time) (int64, error)
	InsertSectionBlockVersion(ctx context.Context, blockID int64, content string, pos int, humanAgentID int64, now time.Time) error
}

// Runs inside the caller's transaction.
type DeckFileInsertRepository interface {
	LockDeckAttachmentForFile(ctx context.Context, deckID, threadID int64) (LockedBlockDeck, error)
	LockDeckForFile(ctx context.Context, deckID int64) (string, int, error)
	ShiftDeckBlocksForFile(ctx context.Context, deckID int64, fromPosition int) error
	InsertAttachmentBlock(ctx context.Context, in InsertAttachmentBlockParams) (int64, error)
	InsertAttachmentBlockVersion(ctx context.Context, in InsertAttachmentBlockVersionParams) error
}
