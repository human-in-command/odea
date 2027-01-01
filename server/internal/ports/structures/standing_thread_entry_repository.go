package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type StandingThreadEntryRepository interface {
	EnterOwner(ctx context.Context, threadID, ownerUserID int64, now time.Time) error
	EnterStandingThread(ctx context.Context, threadID int64, sessionIDs []int64, now time.Time) error
	SettlePlanWake(ctx context.Context, threadID int64, rule domain.PlanWakeRule) error
}
