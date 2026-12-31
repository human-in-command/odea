package ui

import (
	"context"

	"odea/server/internal/domain"
)

type ThreadSessionProjectRow struct {
	ThreadID     int64
	IsCurrent    bool
	IsHuman      bool
	Input        domain.SessionProjectInput
	MachineOwner int64
}

// Parameters holds only the level and rank keys of the spawn action (null when it has none).
type OverviewSessionExtraRow struct {
	SessionID    int64
	Input        domain.SessionProjectInput
	MachineOwner int64
	Parameters   []byte
}

type ThreadContextInputs struct {
	Rows        []ThreadSessionProjectRow
	RowsErr     error
	AwaitingIDs []int64
	AwaitingErr error
	WakeupIDs   []int64
	WakeupErr   error
}

type UIThreadContextRepository interface {
	LoadThreadContextInputs(ctx context.Context, threadIDs []int64, userID int64) ThreadContextInputs
	UserSpaceExists(ctx context.Context, userID int64, key string) (bool, error)
	// Sessions without an agent or a machine are left out.
	ListOverviewSessionExtras(ctx context.Context, sessionIDs []int64) ([]OverviewSessionExtraRow, error)
}
