package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type StandingThreadRepository interface {
	ListStandingThreads(ctx context.Context, crewID int64) ([]domain.CrewThreadOrigin, error)
	OpenStandingThread(ctx context.Context, origin domain.CrewThreadOrigin, thread domain.Thread, withOwner bool) (int64, error)
	LeaveStandingThreads(ctx context.Context, threadIDs []int64, now time.Time) error
	ReserveThreadsToOwner(ctx context.Context, crewID int64, keys []domain.PlanThreadKey, now time.Time) error
	EnterOwner(ctx context.Context, threadID, ownerUserID int64, now time.Time) error
	EnterStandingThread(ctx context.Context, threadID int64, sessionIDs []int64, now time.Time) error
	PinThreadDocuments(ctx context.Context, threadID int64, pins []domain.CrewPin, now time.Time) error
}
