package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type SeatReleaseRepository interface {
	ListSeatStandingThreads(ctx context.Context, crewID, sessionID int64) ([]domain.SeatStandingThread, error)
	ListOpenCrewThreads(ctx context.Context, crewID int64) ([]domain.CrewThreadOrigin, error)
	PassOnRequests(ctx context.Context, leave domain.SeatLeave, now time.Time) ([]domain.MovedRequest, error)
	EndSeatHold(ctx context.Context, ownerUserID, holdID int64, end domain.SeatHoldEnd, now time.Time) error
	TellFreedSession(ctx context.Context, sessionID int64, line string, now time.Time) error
}
