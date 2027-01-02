package structures

import (
	"context"
	"time"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

type quietThreads struct {
	structuresports.ThreadLinkRepository
}

func (quietThreads) ListStandingThreads(context.Context, int64) ([]domain.CrewThreadOrigin, error) {
	return nil, nil
}

func (quietThreads) OpenStandingThread(context.Context, domain.CrewThreadOrigin, domain.Thread, bool) (int64, error) {
	return 1, nil
}

func (quietThreads) LeaveStandingThreads(context.Context, []int64, time.Time) error { return nil }

func (quietThreads) ReserveThreadsToOwner(context.Context, int64, []domain.PlanThreadKey, time.Time) error {
	return nil
}

func (quietThreads) EnterOwner(context.Context, int64, int64, time.Time) error { return nil }

func (quietThreads) EnterStandingThread(context.Context, int64, domain.SeatKey, []int64, time.Time) error {
	return nil
}

func (quietThreads) SettleCrewWakes(context.Context, int64) error { return nil }

func (quietThreads) PinThreadDocuments(context.Context, int64, []domain.CrewPin, time.Time) error {
	return nil
}

func (quietThreads) ListCrewDocuments(context.Context, int64) (map[domain.PlanDocumentKey]int64, error) {
	return nil, nil
}

func (quietThreads) SaveCrewDocuments(context.Context, int64, map[domain.PlanDocumentKey]int64) error {
	return nil
}

func (*oneStructure) ListSeatSessions(context.Context, int64) (map[domain.SeatKey][]int64, error) {
	return nil, nil
}
