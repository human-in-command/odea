package orchestration

import (
	"context"

	"odea/server/internal/domain"
)

// AuthzRepository provides authorization and session-lifecycle queries used by
// launch, termination, handoff ZDR checks, and dead-session closure.
type AuthzRepository interface {
	IsLiaisonSession(ctx context.Context, sessionID int64) (bool, error)
	TakesPartInTeamThread(ctx context.Context, sessionID int64) (bool, error)
	GetSessionLineage(ctx context.Context, sessionID int64) ([]int64, error)
	GetSessionTerminationState(ctx context.Context, sessionID int64) (domain.SessionTerminationState, error)
	RemoveSessionFromOpenThreads(ctx context.Context, sessionID int64) error
}
