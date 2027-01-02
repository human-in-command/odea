package launch

import "context"

type SeatReleaseRepository interface {
	UnclaimedSeatOwner(ctx context.Context, actionID int64) (int64, error)
}
