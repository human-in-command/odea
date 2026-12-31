package runtime

import (
	"context"

	"odea/server/internal/domain"
)

type DeliveryStateRepository interface {
	GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error)
}
