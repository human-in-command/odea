package shared

import (
	"context"

	"odea/server/internal/domain"
)

type GestureRule interface {
	ObserveGesture(ctx context.Context, asked domain.AskedGesture) error
	FindCrewOwner(ctx context.Context, threadID int64) int64
	StopGesture(ctx context.Context, stopped *domain.StoppedGesture, kept domain.KeptGesture) error
}
