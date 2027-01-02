package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type PlanWakeupRepository interface {
	ListPlanWakeups(ctx context.Context, threadID int64) ([]domain.PlanWakeupRecord, error)
	CreatePlanWakeups(ctx context.Context, origin domain.CrewThreadOrigin, wakeups []domain.Wakeup) error
	StopPlanWakeups(ctx context.Context, wakeupIDs []int64, reason string, at time.Time) error
	StopCrewThreadWakeups(ctx context.Context, threadIDs []int64, reason string, at time.Time) error
	StopCrewWakeups(ctx context.Context, crewID int64, reason string, at time.Time) error
}
