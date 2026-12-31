package handoff

import (
	"context"

	"odea/server/internal/domain"
)

// DeliveryRepository reads the delivery state of one session.
type DeliveryRepository interface {
	GetDeliverySessionState(ctx context.Context, sessionID int64) (domain.DeliverySessionState, error)
}

type DeliveryStateRepository interface {
	GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error)
}
