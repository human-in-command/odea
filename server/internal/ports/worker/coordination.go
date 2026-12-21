package worker

import (
	"context"
	"time"
)

// ThreadAudience lists the event fan-out targets for a thread.
type ThreadAudience struct {
	ThreadID    int64
	OwnerUserID *int64
	TeamID      *int64
	MachineIDs  []int64
	UserIDs     []int64
}

// LockRepository coordinates multi-instance worker ticks using PostgreSQL
// session-scoped advisory locks.
type LockRepository interface {
	WithAdvisoryLock(ctx context.Context, lockKey int64, fn func(ctx context.Context) error) (bool, error)
}

// ThreadOutputRepository writes system lines and breadcrumbs and reads thread
// event audiences on behalf of background worker ticks.
type ThreadOutputRepository interface {
	InsertSystemMessage(ctx context.Context, threadID int64, content, event string, eventData []byte, causedByAgent, causedBySession *int64, now time.Time) (int64, bool, error)
	GetThreadAudience(ctx context.Context, threadID int64) (ThreadAudience, error)
	InsertBreadcrumb(ctx context.Context, toAgent int64, toSession, threadID *int64, kind, line string, fromAgent *int64, now time.Time) (int64, error)
}
