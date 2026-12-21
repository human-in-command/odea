package worker

import (
	"context"
	"time"
)

// WakeupRow holds a scheduled wakeup row joined with its thread and setter
// metadata, claimed atomically with FOR UPDATE SKIP LOCKED.
type WakeupRow struct {
	ID              int64
	ThreadID        int64
	Number          int
	Body            string
	FirstFireAt     time.Time
	IntervalSeconds *int
	Days            string
	EndsAt          time.Time
	NextFireAt      *time.Time
	FireCount       int
	SetByAgent      int64
	SetBySession    *int64
	SetByHandle     string
	ThreadState     string
	ThreadScope     string
	ThreadOwnerID   *int64
	ThreadTeamID    *int64
}

// WakeupRepository persists scheduled wakeup claims and state transitions.
type WakeupRepository interface {
	ListWakeupsOnClosedThreads(ctx context.Context) ([]WakeupRow, error)
	ClaimDueWakeups(ctx context.Context, now time.Time, limit int) ([]WakeupRow, error)
	CountWakeupRecipients(ctx context.Context, threadID int64) (int, error)
	MarkWakeupFired(ctx context.Context, id int64, msgID int64, listeningCount int, nextFireAt *time.Time, state, endReason string, now time.Time) error
	StopWakeup(ctx context.Context, id int64, state, endReason string, now time.Time) (bool, error)
}
