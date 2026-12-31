package toolaccounts

import (
	"context"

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

type DeliveryStateRepository interface {
	GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error)
	GetOwnerCreditAndSuspensionStates(ctx context.Context, ownerUserID int64, sessions []DeliverySessionCreditInput, installations []domain.Installation) (map[int64]domain.DeliverySessionState, error)
}
