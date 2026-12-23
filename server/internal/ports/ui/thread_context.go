package ui

import (
	"context"

	"odea/server/internal/domain"
)

// ThreadSessionProjectRow holds a session's project fields and machine owner
// for one thread in a thread-context lookup.
type ThreadSessionProjectRow struct {
	ThreadID     int64
	IsCurrent    bool
	IsHuman      bool
	Input        domain.SessionProjectInput
	MachineOwner int64
}

// OverviewSessionExtraRow holds a session's project fields, machine owner and Parameters,
// a JSON object with only the "level" and "rank" keys of its spawn action's parameters
// (both null when it has none).
type OverviewSessionExtraRow struct {
	SessionID    int64
	Input        domain.SessionProjectInput
	MachineOwner int64
	Parameters   []byte
}

// UIThreadContextRepository reads thread-context inputs, user space existence,
// and overview session project rows.
type UIThreadContextRepository interface {
	ListThreadSessionProjectRows(ctx context.Context, threadIDs []int64) ([]ThreadSessionProjectRow, error)
	ListThreadsAwaitingUser(ctx context.Context, threadIDs []int64, userID int64) ([]int64, error)
	ListThreadsWithUserWakeup(ctx context.Context, threadIDs []int64, userID int64) ([]int64, error)
	UserSpaceExists(ctx context.Context, userID int64, key string) (bool, error)
	// ListOverviewSessionExtras reads, in one query, the project fields, machine owner and
	// launch level keys of sessions. Sessions without an agent or a machine are left out.
	ListOverviewSessionExtras(ctx context.Context, sessionIDs []int64) ([]OverviewSessionExtraRow, error)
}
