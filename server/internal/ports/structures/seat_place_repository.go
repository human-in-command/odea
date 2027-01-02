package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SeatPlaceRepository interface {
	ListSeatPlaces(ctx context.Context, crewID int64) ([]domain.SeatPlace, error)
	ListSeatPlaceLoads(ctx context.Context, crewID int64) ([]domain.SeatPlaceLoad, error)
	StopSeat(ctx context.Context, crewID int64, seat, countsFor domain.SeatKey, now time.Time) error
	StopCrewLaunchedHolds(ctx context.Context, crewID int64, now time.Time) (map[domain.SeatKey][]int64, error)
	ListStoppingSessions(ctx context.Context, askedBefore time.Time) ([]domain.StoppingSession, error)
}
