package runtime

import (
	"context"

	"odea/server/internal/domain"
)

type SpawnActionRepository interface {
	FindSpawnActionForSession(ctx context.Context, sessionID, machineID int64, sessionKey string) (domain.Action, error)
}
