package machines

import (
	"context"

	"odea/server/internal/domain"
)

type ProjectCommands interface {
	LockMachineForProjectCommands(ctx context.Context, machineID int64) (ownerUserID int64, err error)
	ListProjectCommandSets(ctx context.Context, machineID int64) ([]domain.ProjectCommandSet, error)
	SaveProjectCommandSet(ctx context.Context, set domain.ProjectCommandSet) (int64, error)
	CountUnapprovedProjectCommands(ctx context.Context, ownerUserID int64) (map[int64]int, error)
	DeleteProjectCommandSet(ctx context.Context, setID int64) error
}
