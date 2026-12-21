package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ActionRepository manages connector action claims, lookups, completions,
// and system notices.
type ActionRepository interface {
	PostThreadSystemMessage(ctx context.Context, threadID int64, content, event string, eventData []byte, now time.Time) (int64, error)
	GetActionByID(ctx context.Context, id int64) (domain.Action, error)
	GetActionOwnership(ctx context.Context, actionID int64) (machineID int64, ownerUserID int64, err error)
	ClaimPendingActionsForMachine(ctx context.Context, machineID int64, limit int) ([]domain.Action, error)
	CompleteAction(ctx context.Context, actionID int64, state string, result []byte, finishedAt time.Time) (domain.Action, error)
}

// SpawnActionRepository manages session spawn-action lookups, availability
// liaison links, and turn/wake failure transitions.
type SpawnActionRepository interface {
	FailSpawnAction(ctx context.Context, actionID int64, result []byte, now time.Time) (bool, error)
	SessionHasWritten(ctx context.Context, sessionID int64) (bool, error)
	ThreadForWakeFailure(ctx context.Context, sessionID int64) (int64, error)
	FindSpawnActionForSession(ctx context.Context, sessionID, machineID int64, sessionKey string) (domain.Action, error)
	LinkAvailabilityLiaison(ctx context.Context, availabilityID, sessionID int64) error
}
