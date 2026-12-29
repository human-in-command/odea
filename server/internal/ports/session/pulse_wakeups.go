package session

import (
	"context"

	"odea/server/internal/domain"
)

type SessionPulseWakeupRepository interface {
	ListPulseScheduledWakeups(ctx context.Context, actor domain.Actor, threadIDs []int64) ([]PulseScheduledWakeupRow, error)
}
