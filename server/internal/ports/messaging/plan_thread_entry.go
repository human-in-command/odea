package messaging

import (
	"context"

	"odea/server/internal/domain"
)

type PlanThreadEntryRepository interface {
	FindPlanThreadEntry(ctx context.Context, threadID, sessionID int64) (domain.PlanThreadEntry, bool, error)
	SettlePlanWake(ctx context.Context, threadID int64, rule domain.PlanWakeRule) error
}
