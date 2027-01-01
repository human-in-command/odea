package shared

import (
	"context"

	"odea/server/internal/domain"
)

type GestureRule interface {
	ObserveGesture(ctx context.Context, asked domain.AskedGesture) error
}
