package structures

import (
	"context"

	"odea/server/internal/domain"
)

type SeatOccupantRepository interface {
	ListSeatOccupants(ctx context.Context, crewIDs []int64) ([]domain.SeatOccupant, error)
	LockSeatOccupancy(ctx context.Context, crewID, sessionID int64) (domain.SeatOccupancy, error)
}
