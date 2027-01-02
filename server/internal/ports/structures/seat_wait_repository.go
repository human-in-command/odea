package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SeatWaitRepository interface {
	ListFollowedCrews(ctx context.Context) ([]domain.FollowedCrew, error)
	ListAwaitedRequests(ctx context.Context, crewID int64) ([]domain.AwaitedRequest, error)
	RemindRequest(ctx context.Context, crewID int64, request domain.AwaitedRequest, now time.Time) (bool, error)
	MoveRequest(ctx context.Context, move domain.RequestMove, now time.Time) (domain.MovedRequest, bool, error)
	ForgetRequests(ctx context.Context, crewID int64, statusIDs []int64) error
	PassOnRequests(ctx context.Context, leave domain.SeatLeave, now time.Time) ([]domain.MovedRequest, error)
}
