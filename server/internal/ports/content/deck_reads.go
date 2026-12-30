package content

import (
	"context"
	"time"
)

// DeckReadState is what a human has done with a deck: when they opened it,
// when they filed it, and the comment stored with the filing.
type DeckReadState struct {
	SeenAt   *time.Time
	OpenedAt *time.Time
	FiledAt  *time.Time
	Comment  *string
}

// DeckBlockStats aggregates the blocks of a deck for its list row. The awaited
// decisions are not part of it: the handler derives them from the blocks it reads.
type DeckBlockStats struct {
	BlockCount int
	VersionMax int
	MaxUpdated *time.Time
}

// DeckReadStateRepository loads deck reading state and summary aggregates.
type DeckReadStateRepository interface {
	GetDeckReadState(ctx context.Context, userID, deckID int64) (DeckReadState, bool, error)
	ListDeckReadStates(ctx context.Context, userID int64, deckIDs []int64) (map[int64]DeckReadState, error)
	// RecordDeckVisit marks a deck as seen and opened by a human; it reports
	// whether the deck belongs to that thread at all.
	RecordDeckVisit(ctx context.Context, userID, deckID, threadID int64, now time.Time) (bool, error)
	LoadDeckBlockStats(ctx context.Context, deckIDs []int64) (map[int64]DeckBlockStats, error)
	CountDeckRemarks(ctx context.Context, deckIDs []int64) (map[int64]int, error)
}
