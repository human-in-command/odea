package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// OrphanAction holds an open action evaluated for orphan expiration.
type OrphanAction struct {
	ID                   int64
	Type                 string
	State                string
	TargetSessionID      *int64
	TargetInstallationID *int64
	OriginThreadID       *int64
	MachineName          string
	Parameters           []byte
	Result               []byte
	RequestedAt          time.Time
}

// ActionRepository creates worker-initiated host actions and expires orphan actions.
type ActionRepository interface {
	CreateWorkerAction(ctx context.Context, a domain.Action) (domain.Action, error)
	FindSpawnActionForSession(ctx context.Context, sessionID, machineID int64, sessionKey string) (domain.Action, error)
	ListOpenActions(ctx context.Context) ([]OrphanAction, error)
	FailOrphanAction(ctx context.Context, actionID int64, expectedState string, result []byte, now time.Time) (bool, error)
}
