package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SeatWorkRepository interface {
	ListOpenRequests(ctx context.Context, sessionIDs, threadIDs []int64) ([]domain.SeatWorkRequest, error)
	ListOpenedThreads(ctx context.Context, crewID int64, seat domain.SeatKey) ([]domain.SeatWorkThread, error)
	PassRequests(ctx context.Context, pass domain.SeatRequestPass, now time.Time) ([]int64, error)
}
