package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SeatRequestRepository interface {
	FindSeatRequestWait(ctx context.Context, statusID int64) (domain.SeatWait, bool, error)
	RestartSeatRequest(ctx context.Context, statusID int64, now time.Time) error
	ListOpenSeatRequests(ctx context.Context, sessionID int64) ([]domain.SeatWorkRequest, error)
}
