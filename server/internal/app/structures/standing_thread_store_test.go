package structures

import (
	"context"
	"maps"
	"slices"
	"time"

	"odea/server/internal/domain"
)

type openedThread struct {
	origin    domain.CrewThreadOrigin
	thread    domain.Thread
	withOwner bool
	entered   []int64
	pins      []domain.CrewPin
	reserved  bool
	approved  []domain.ThreadReader
	isClosed  bool
	left      []int64
	rewritten []string
}

type threadStore struct {
	opened  []*openedThread
	settled []int64
	named   map[int64]map[domain.PlanDocumentKey]int64
	links   linkStore
}

func (store *threadStore) ListStandingThreads(_ context.Context, crewID int64) ([]domain.CrewThreadOrigin, error) {
	var origins []domain.CrewThreadOrigin
	for _, opened := range store.opened {
		if opened.origin.CrewID == crewID && opened.origin.IsKept {
			origins = append(origins, opened.origin)
		}
	}
	return origins, nil
}

func (store *threadStore) OpenStandingThread(_ context.Context, origin domain.CrewThreadOrigin, thread domain.Thread, withOwner bool) (int64, error) {
	origin.ThreadID, origin.IsKept = int64(len(store.opened)+1), true
	store.opened = append(store.opened, &openedThread{origin: origin, thread: thread, withOwner: withOwner})
	return origin.ThreadID, nil
}

func (store *threadStore) LeaveStandingThreads(_ context.Context, threadIDs []int64, _ time.Time) error {
	for _, threadID := range threadIDs {
		store.opened[threadID-1].origin.IsKept = false
	}
	return nil
}

func (store *threadStore) ReserveThreadsToOwner(_ context.Context, crewID int64, keys []domain.PlanThreadKey, _ time.Time) error {
	for _, opened := range store.opened {
		if opened.origin.CrewID == crewID {
			opened.reserved = slices.Contains(keys, opened.origin.Key)
		}
	}
	return nil
}

func (store *threadStore) EnterOwner(_ context.Context, threadID, _ int64, _ time.Time) error {
	store.opened[threadID-1].withOwner = true
	return nil
}

func (store *threadStore) EnterStandingThread(_ context.Context, threadID int64, _ domain.SeatKey, sessionIDs []int64, _ time.Time) error {
	store.opened[threadID-1].entered = append(store.opened[threadID-1].entered, sessionIDs...)
	return nil
}

func (store *threadStore) SettleCrewWakes(_ context.Context, crewID int64) error {
	store.settled = append(store.settled, crewID)
	return nil
}

func (store *threadStore) PinThreadDocuments(_ context.Context, threadID int64, pins []domain.CrewPin, _ time.Time) error {
	store.opened[threadID-1].pins = pins
	return nil
}

func (store *threadStore) ListCrewDocuments(_ context.Context, crewID int64) (map[domain.PlanDocumentKey]int64, error) {
	return maps.Clone(store.named[crewID]), nil
}

func (store *threadStore) SaveCrewDocuments(_ context.Context, crewID int64, documents map[domain.PlanDocumentKey]int64) error {
	store.named[crewID] = maps.Clone(documents)
	return nil
}
