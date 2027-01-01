package toolaccounts

import (
	"context"

	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

func (s *Service) GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error) {
	return s.stores.DeliveryState.GetDeliverySessionStates(ctx, sessionIDs)
}

func (s *Service) GetOwnerCreditAndSuspensionStates(
	ctx context.Context,
	ownerUserID int64,
	sessions []toolaccountsports.DeliverySessionCreditInput,
	installations []domain.Installation,
) (map[int64]domain.DeliverySessionState, error) {
	return s.stores.DeliveryState.GetOwnerCreditAndSuspensionStates(ctx, ownerUserID, sessions, installations)
}
