package content

import (
	"context"
	"time"
)

type DeckReadState struct {
	SeenAt   *time.Time
	OpenedAt *time.Time
	FiledAt  *time.Time
	Comment  *string
}

// Awaited decisions are not here: the handler derives them from the blocks it reads.
type DeckBlockStats struct {
	BlockCount int
	VersionMax int
	MaxUpdated *time.Time
}

type DeckReadStateRepository interface {
	GetDeckReadState(ctx context.Context, userID, deckID int64) (DeckReadState, bool, error)
	ListDeckReadStates(ctx context.Context, userID int64, deckIDs []int64) (map[int64]DeckReadState, error)
	// The bool is false when the deck does not belong to that thread.
	RecordDeckVisit(ctx context.Context, userID, deckID, threadID int64, now time.Time) (bool, error)
	LoadDeckBlockStats(ctx context.Context, deckIDs []int64) (map[int64]DeckBlockStats, error)
	CountDeckRemarks(ctx context.Context, deckIDs []int64) (map[int64]int, error)
}
