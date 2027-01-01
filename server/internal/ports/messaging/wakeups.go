package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type WakeupRepository interface {
	CreateWakeup(ctx context.Context, w domain.Wakeup) (domain.Wakeup, error)
	ListWakeups(ctx context.Context, threadID int64, includeAll bool) ([]domain.Wakeup, error)
	WithdrawWakeup(ctx context.Context, threadID int64, number int, reason string, at time.Time) (domain.Wakeup, error)
	StopActiveWakeupsForThread(ctx context.Context, threadID int64, reason string, at time.Time) ([]int, error)
	ResolveSessionLineageID(ctx context.Context, sessionID int64) (int64, error)
	FindThreadCrewPlan(ctx context.Context, threadID int64) (domain.CrewThreadOrigin, domain.StructurePlan, bool, bool, error)
}

type PlanWakeupRepository interface {
	FindThreadCrewAudience(ctx context.Context, threadID, sessionID int64) (domain.CrewAudience, bool, error)
	FindCrewWakeupAccess(ctx context.Context, threadID int64, number int) (domain.CrewWakeupAccess, bool, error)
	ListActivePlanWakeups(ctx context.Context, threadID int64) ([]domain.ActivePlanWakeup, error)
	CreatePlanWakeups(ctx context.Context, origin domain.CrewThreadOrigin, wakeups []domain.Wakeup) error
	StopPlanWakeups(ctx context.Context, wakeupIDs []int64, reason string, at time.Time) error
}
