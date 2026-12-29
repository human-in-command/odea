package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ParticipantReadRepository queries thread participant memberships and counts.
type ParticipantReadRepository interface {
	ListParticipants(ctx context.Context, threadID int64) ([]domain.ThreadParticipant, error)
	ListParticipantsByThreads(ctx context.Context, threadIDs []int64) (map[int64][]domain.ThreadParticipant, error)
	FindParticipant(ctx context.Context, threadID, agentID int64, sessionID *int64) (domain.ThreadParticipant, bool, error)
	GetThreadMaxMessageID(ctx context.Context, threadID int64) (int64, error)
	CountThreadParticipants(ctx context.Context, threadID int64) (int, error)
}

// ParticipantWriteRepository adds and removes thread participant memberships.
type ParticipantWriteRepository interface {
	AddParticipant(ctx context.Context, p domain.ThreadParticipant) (domain.ThreadParticipant, bool, error)
	RemoveParticipant(ctx context.Context, threadID, agentID int64, sessionID *int64) (int64, error)
	UnblockQuestionsOnParticipantLeave(ctx context.Context, threadID, agentID int64, userID *int64, now time.Time) ([]domain.QuestionUnblocked, error)
}
