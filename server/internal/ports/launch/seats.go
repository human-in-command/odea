package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SeatRepository interface {
	SeatLaunchedSession(ctx context.Context, actionID, sessionID int64, now time.Time) (domain.SeatArrival, error)
	EnterSeatThreads(ctx context.Context, sessionID int64, now time.Time) error
	CheckLaunchedSeat(ctx context.Context, launch domain.SeatLaunch) error
	ReserveLaunchedSeat(ctx context.Context, launch domain.SeatLaunch, now time.Time) (*domain.LaunchedSeat, error)
	RepeatSeatReservation(ctx context.Context, failedActionID, nextActionID int64, now time.Time) error
	SignalCurrentRelay(ctx context.Context, sessionID int64, line string, now time.Time) error
}
