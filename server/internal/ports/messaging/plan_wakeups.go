package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type PlanWakeupRepository interface {
	FindThreadCrewAudience(ctx context.Context, threadID, sessionID int64) (domain.CrewAudience, bool, error)
	FindCrewWakeupAccess(ctx context.Context, threadID int64, number int) (domain.CrewWakeupAccess, bool, error)
	ListPlanWakeups(ctx context.Context, threadID int64) ([]domain.PlanWakeupRecord, error)
	CreatePlanWakeups(ctx context.Context, origin domain.CrewThreadOrigin, wakeups []domain.Wakeup) error
	StopPlanWakeups(ctx context.Context, wakeupIDs []int64, reason string, at time.Time) error
}
