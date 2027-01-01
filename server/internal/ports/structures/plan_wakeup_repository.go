package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type PlanWakeupRepository interface {
	ListActivePlanWakeups(ctx context.Context, threadID int64) ([]domain.ActivePlanWakeup, error)
	CreatePlanWakeups(ctx context.Context, origin domain.CrewThreadOrigin, wakeups []domain.Wakeup) error
	StopPlanWakeups(ctx context.Context, wakeupIDs []int64, reason string, at time.Time) error
	StopCrewThreadWakeups(ctx context.Context, threadIDs []int64, reason string, at time.Time) error
}
