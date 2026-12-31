package orchestration

import (
	"context"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

// GetDeliverySessionStates exposes the batch delivery-state read of the
// orchestration repository to the worker's warm-hibernation tick.
func (s *Service) GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error) {
	return s.stores.DeliveryState.GetDeliverySessionStates(ctx, sessionIDs)
}

// GetOwnerCreditAndSuspensionStates evaluates switching suspensions and quota
// pauses for an owner's sessions from already-loaded session/installation data.
func (s *Service) GetOwnerCreditAndSuspensionStates(
	ctx context.Context,
	ownerUserID int64,
	sessions []orchestrationports.DeliverySessionCreditInput,
	installations []domain.Installation,
) (map[int64]domain.DeliverySessionState, error) {
	return s.stores.DeliveryState.GetOwnerCreditAndSuspensionStates(ctx, ownerUserID, sessions, installations)
}
