package structures

import (
	"context"

	"odea/server/internal/domain"
)

type SeatWakeRepository interface {
	ClaimSeatWakes(ctx context.Context) ([]domain.SeatWake, error)
}
