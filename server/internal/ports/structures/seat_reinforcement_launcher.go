package structures

import (
	"context"

	"odea/server/internal/domain"
)

type SeatReinforcementLauncher interface {
	LaunchSeatReinforcement(ctx context.Context, request domain.ReinforcementLaunchRequest) (int64, error)
}
