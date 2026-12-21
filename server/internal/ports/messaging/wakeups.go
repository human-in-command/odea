package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// WakeupRepository manages thread wakeup schedules and lifecycle transitions.
type WakeupRepository interface {
	CreateWakeup(ctx context.Context, w domain.Wakeup) (domain.Wakeup, error)
	ListWakeups(ctx context.Context, threadID int64, includeAll bool) ([]domain.Wakeup, error)
	WithdrawWakeup(ctx context.Context, threadID int64, number int, reason string, at time.Time) (domain.Wakeup, error)
	StopActiveWakeupsForThread(ctx context.Context, threadID int64, reason string, at time.Time) ([]int, error)
}
