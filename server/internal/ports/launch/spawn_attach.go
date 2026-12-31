package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// SpawnAttachRepository attaches spawned sessions to unattached spawn actions
// and auto-joins them to launch threads.
type SpawnAttachRepository interface {
	FindUnattachedSpawnActionBySessionKey(ctx context.Context, machineID int64, sessionKey string) (domain.Action, error)
	AttachSessionToSpawnAction(ctx context.Context, actionID, sessionID int64) (bool, error)
	AutoJoinSpawnedSession(ctx context.Context, threadID, agentID, sessionID int64, addedBy *int64, briefMessageID int64, systemContent string, eventData []byte, now time.Time) (bool, int64, error)
}
