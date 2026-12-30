package machines

import (
	"context"
	"time"
)

type ToolUpdates interface {
	GetToolUpdateTarget(ctx context.Context, machineID, ownerUserID int64, tool string) (ToolUpdateTarget, error)
	FindOpenToolUpdate(ctx context.Context, installationID int64) (actionID int64, state string, err error)
	CreateToolUpdateAction(ctx context.Context, installationID int64, requesterHandle string, parameters []byte, now time.Time) (int64, error)
}
