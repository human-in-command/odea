package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type ThreadParticipantEndpoint struct {
	MachineID int64
	UserID    int64
}

type DeckFeedbackLookup struct {
	At  time.Time
	New []int64
}

type SupportRepository interface {
	GetThreadOwnerUserID(ctx context.Context, threadID int64) (*int64, error)
	GetThreadWakeupOwnerAndTeam(ctx context.Context, threadID int64) (*int64, *int64, error)
	ListThreadParticipantEndpoints(ctx context.Context, threadID int64) ([]ThreadParticipantEndpoint, error)
	ListDeckFeedbackSends(ctx context.Context, deckID int64, threadIDs []int64) ([]domain.DeckSend, error)
	ListDeckBlocksModifiedAfter(ctx context.Context, deckID int64, after time.Time) ([]int64, error)
}
