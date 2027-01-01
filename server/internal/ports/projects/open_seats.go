package projects

import (
	"context"

	"odea/server/internal/domain"
)

type OpenSeats interface {
	ReadOpenSeatsOf(ctx context.Context, ownerUserID int64) ([]domain.OpenSeatEntry, error)
}
