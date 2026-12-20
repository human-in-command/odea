package ports

import (
	"context"
	"time"
)

// ThreadParticipantEndpoint identifies a machine and user channel for a thread
// participant when broadcasting wakeup events.
type ThreadParticipantEndpoint struct {
	MachineID int64
	UserID    int64
}

// DeckFeedbackLookup is the last feedback round of a decide deck and the block
// IDs added or edited by agents since that round.
type DeckFeedbackLookup struct {
	At  time.Time
	New []int64
}

// ContentSupportRepository provides thread ownership, wakeup target, and deck
// feedback lookup queries used by content handlers.
type ContentSupportRepository interface {
	GetThreadOwnerUserID(ctx context.Context, threadID int64) (*int64, error)
	GetThreadWakeupOwnerAndTeam(ctx context.Context, threadID int64) (*int64, *int64, error)
	ListThreadParticipantEndpoints(ctx context.Context, threadID int64) ([]ThreadParticipantEndpoint, error)
	GetLatestDeckFeedbackTimestamp(ctx context.Context, deckID int64, threadIDs []int64) (time.Time, bool, error)
	ListDeckBlocksModifiedAfter(ctx context.Context, deckID int64, after time.Time) ([]int64, error)
}
