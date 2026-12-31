package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// DeliverySessionCreditInput carries the session attributes needed to evaluate
// switching suspensions and quota-exhaustion pauses without re-reading sessions.
type DeliverySessionCreditInput struct {
	SessionID      int64
	MachineID      int64
	Adapter        string
	AgentType      string
	Model          string
	ToolAccountID  *int64
	InstallationID *int64
}

// DeliveryStateRepository reads batch session/credit states and updates
// turn-failure blockage state.
type DeliveryStateRepository interface {
	GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error)
	GetOwnerCreditAndSuspensionStates(ctx context.Context, ownerUserID int64, sessions []DeliverySessionCreditInput, installations []domain.Installation) (map[int64]domain.DeliverySessionState, error)
	// SetTurnFailureBlockage records a failed turn on the session: author
	// 'turn'. ClearTurnBlockage clears only a 'turn' state (no-op otherwise):
	// only a turn that really succeeds lifts a turn failure.
	SetTurnFailureBlockage(ctx context.Context, sessionID int64, cause, kind string, now time.Time) error
	ClearTurnBlockage(ctx context.Context, sessionID int64) error
}

// DeliveryRepository reads the delivery state of one session.
type DeliveryRepository interface {
	GetDeliverySessionState(ctx context.Context, sessionID int64) (domain.DeliverySessionState, error)
}
