package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type CrewSeatRepository interface {
	ListSeatSessions(ctx context.Context, crewID int64) (map[domain.SeatKey][]int64, error)
	ListSeatHolders(ctx context.Context, crewID int64) (map[domain.SeatKey][]string, error)
	ListSeatLoads(ctx context.Context, crewID int64, seats []domain.SeatKey) (map[domain.SeatKey][]domain.SeatHolderLoad, error)
	EndOtherSeatHolds(ctx context.Context, crewID int64, kept []domain.SeatKey, now time.Time) (map[domain.SeatKey][]int64, error)
	TellSession(ctx context.Context, sessionID int64, line string, now time.Time) error
	GetSessionSeat(ctx context.Context, ownerUserID, sessionID int64) (domain.SeatKey, int64, error)
	HoldSeat(ctx context.Context, ownerUserID, crewID int64, seat domain.SeatKey, sessionID int64, placement domain.SeatPlacement, now time.Time) (int64, error)
}
