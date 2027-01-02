package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// Claimed atomically with FOR UPDATE SKIP LOCKED.
type WakeupRow struct {
	ID              int64
	ThreadID        int64
	Number          int
	Body            string
	FirstFireAt     time.Time
	IntervalSeconds *int
	Days            string
	EndsAt          *time.Time
	NextFireAt      *time.Time
	FireCount       int
	SetByAgent      int64
	SetBySession    *int64
	SetByHandle     string
	ThreadState     string
	ThreadScope     string
	ThreadOwnerID   *int64
	ThreadTeamID    *int64
	TargetCrewID    *int64
	TargetSeats     []domain.SeatKey
	TargetLineageID *int64
}

type WakeupRecipientTarget struct {
	SessionID int64
	LineageID int64
}

type WakeupRecipients struct {
	Targets    []WakeupRecipientTarget
	EmptySeats []domain.SeatKey
	Targeted   bool
}

type WakeupRepository interface {
	ListWakeupsOnClosedThreads(ctx context.Context) ([]WakeupRow, error)
	ClaimDueWakeups(ctx context.Context, now time.Time, limit int) ([]WakeupRow, error)
	ResolveWakeupRecipients(ctx context.Context, w WakeupRow) (WakeupRecipients, error)
	MarkWakeupFired(ctx context.Context, id int64, msgID int64, listeningCount int, nextFireAt *time.Time, state, endReason string, now time.Time) error
	StopWakeup(ctx context.Context, id int64, state, endReason string, now time.Time) (bool, error)
}
