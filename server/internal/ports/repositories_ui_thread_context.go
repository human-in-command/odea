package ports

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

// UIThreadContextRepository reads thread-context inputs, user space existence,
// and overview session project rows.
type UIThreadContextRepository interface {
	ListThreadSessionProjectRows(ctx context.Context, threadIDs []int64) ([]ThreadSessionProjectRow, error)
	ListThreadsAwaitingUser(ctx context.Context, threadIDs []int64, userID int64) ([]int64, error)
	ListThreadsWithUserWakeup(ctx context.Context, threadIDs []int64, userID int64) ([]int64, error)
	UserSpaceExists(ctx context.Context, userID int64, key string) (bool, error)
	ListOverviewSessionProjectRows(ctx context.Context, sessionIDs []int64) ([]SessionProjectRow, error)
}
