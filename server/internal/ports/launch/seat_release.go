package launch

import (
	"context"
	"time"
)

type SeatReleaseRepository interface {
	ReleaseFailedLaunchSeat(ctx context.Context, actionID int64, now time.Time) (int64, error)
}
