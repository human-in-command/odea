package structures

import (
	"context"

	"odea/server/internal/domain"
)

type SeatLoadRepository interface {
	ListSeatLoads(ctx context.Context, crewID int64, seats []domain.SeatKey) (map[domain.SeatKey][]domain.SeatHolderLoad, error)
}
