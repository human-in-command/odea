package ports

import (
	"context"

	"odea/server/internal/domain"
)

type GestureObserver interface {
	ObserveGesture(ctx context.Context, asked domain.AskedGesture)
}
