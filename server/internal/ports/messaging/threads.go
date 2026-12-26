package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ApplyThreadGoalInput describes an atomic thread goal update or confirmation
// persisted inside the active transaction.
type ApplyThreadGoalInput struct {
	ThreadID         int64
	OwnerUserID      *int64
	TeamID           *int64
	Goal             string
	Confirmed        bool
	ReviewedAt       time.Time
	ReviewedBy       string
	CausedByAgent    *int64
	CausedBySession  *int64
	SystemContent    string
	SystemEventData  []byte
	BumpLastActivity bool
}

// ThreadQueryRepository queries thread records and thread listings.
type ThreadQueryRepository interface {
	GetThread(ctx context.Context, threadID int64) (domain.Thread, error)
	ListThreads(ctx context.Context, filter domain.ThreadFilter) ([]domain.Thread, int, error)
	ListThreadsByIDs(ctx context.Context, threadIDs []int64) ([]domain.Thread, error)
	// ListThreadIDs returns the IDs of every thread ListThreads would list (limit and
	// cursors ignored), in the same order.
	ListThreadIDs(ctx context.Context, filter domain.ThreadFilter) ([]int64, error)
	// OpenedWithoutCreator reports whether the thread was opened for others, its
	// creator not entering it (the opening event records it).
	OpenedWithoutCreator(ctx context.Context, threadID int64) (bool, error)
}

// ThreadWriteRepository creates threads, locks threads, and updates thread activity.
type ThreadWriteRepository interface {
	CreateThread(ctx context.Context, t domain.Thread) (domain.Thread, error)
	LockThread(ctx context.Context, threadID int64) error
	UpdateThreadLastActivity(ctx context.Context, threadID int64, lastMessageID *int64, at time.Time) error
}

// ThreadLifecycleRepository persists thread state, goal, creator, and mandate transitions.
type ThreadLifecycleRepository interface {
	CloseThread(ctx context.Context, threadID int64, closedByAgentID int64, reason, conclusion string, at time.Time) (domain.Thread, error)
	ReopenThread(ctx context.Context, threadID int64, at time.Time) (domain.Thread, error)
	ApplyThreadGoal(ctx context.Context, in ApplyThreadGoalInput) (int64, error)
	TransferThreadCreator(ctx context.Context, threadID, newAgentID int64, newSessionID *int64) error
	ClearThreadMandate(ctx context.Context, threadID int64) error
}
