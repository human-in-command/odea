package launch

import (
	"context"

	"odea/server/internal/domain"
)

type OwnerSeatReader interface {
	ReadOwnerSeat(ctx context.Context, launch domain.SeatLaunch) (domain.Seat, error)
}
