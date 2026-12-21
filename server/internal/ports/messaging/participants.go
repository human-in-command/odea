package messaging

import (
	"context"

	"odea/server/internal/domain"
)

// ParticipantRepository manages thread participant memberships.
type ParticipantRepository interface {
	AddParticipant(ctx context.Context, p domain.ThreadParticipant) (domain.ThreadParticipant, bool, error)
	ListParticipants(ctx context.Context, threadID int64) ([]domain.ThreadParticipant, error)
	ListParticipantsByThreads(ctx context.Context, threadIDs []int64) (map[int64][]domain.ThreadParticipant, error)
	FindParticipant(ctx context.Context, threadID, agentID int64, sessionID *int64) (domain.ThreadParticipant, bool, error)
	GetThreadMaxMessageID(ctx context.Context, threadID int64) (int64, error)
	RemoveParticipant(ctx context.Context, threadID, agentID int64, sessionID *int64) (int64, error)
	CountThreadParticipants(ctx context.Context, threadID int64) (int, error)
}
