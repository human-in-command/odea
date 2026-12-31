package runtime

import (
	"context"

	"odea/server/internal/domain"
)

// SpawnActionRepository finds the launch a task worker answers to.
type SpawnActionRepository interface {
	FindSpawnActionForSession(ctx context.Context, sessionID, machineID int64, sessionKey string) (domain.Action, error)
}
