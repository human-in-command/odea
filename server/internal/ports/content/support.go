package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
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

// SupportRepository provides thread ownership, wakeup target, and deck
// feedback lookup queries used by content handlers.
type SupportRepository interface {
	GetThreadOwnerUserID(ctx context.Context, threadID int64) (*int64, error)
	GetThreadWakeupOwnerAndTeam(ctx context.Context, threadID int64) (*int64, *int64, error)
	ListThreadParticipantEndpoints(ctx context.Context, threadID int64) ([]ThreadParticipantEndpoint, error)
	ListDeckFeedbackSends(ctx context.Context, deckID int64, threadIDs []int64) ([]domain.DeckSend, error)
	ListDeckBlocksModifiedAfter(ctx context.Context, deckID int64, after time.Time) ([]int64, error)
}
