package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type StandingThreadChangeRepository interface {
	CloseStandingThreads(ctx context.Context, threadIDs []int64, line string, now time.Time) error
	LeaveStandingThread(ctx context.Context, threadID int64, sessionIDs []int64, now time.Time) error
	RewriteStandingThread(ctx context.Context, threadID int64, text domain.PlanThreadText, now time.Time) error
	KeepDetachedReaders(ctx context.Context, crewID, structureID int64, seats []domain.SeatKey) error
}
