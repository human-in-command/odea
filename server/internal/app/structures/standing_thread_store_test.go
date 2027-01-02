package structures

import (
	"context"
	"maps"
	"slices"
	"time"

	"odea/server/internal/domain"
)

type openedThread struct {
	origin     domain.CrewThreadOrigin
	thread     domain.Thread
	withOwner  bool
	entered    []int64
	pins       []domain.CrewPin
	reserved   bool
	approved   []domain.ThreadReader
	isClosed   bool
	closedLine string
	left       []int64
	rewritten  []string
}

type threadStore struct {
	opened     []*openedThread
	settled    []int64
	named      map[int64]map[domain.PlanDocumentKey]int64
	wakeups    []domain.Wakeup
	wakeupCrew map[int64]int64
	links      linkStore
}

func (store *threadStore) ListStandingThreads(_ context.Context, crewID int64) ([]domain.CrewThreadOrigin, error) {
	var origins []domain.CrewThreadOrigin
	for _, opened := range store.opened {
		if opened.origin.CrewID == crewID && opened.origin.Kind == domain.StructureObjectThread && opened.origin.IsKept {
			origin := opened.origin
			origin.IsClosed = opened.isClosed
			origins = append(origins, origin)
		}
	}
	return origins, nil
}

func (store *threadStore) ListOpenTemplateThreads(_ context.Context, crewID int64) ([]domain.CrewThreadOrigin, error) {
	var origins []domain.CrewThreadOrigin
	for _, opened := range store.opened {
		if opened.origin.CrewID == crewID && opened.origin.Kind == domain.StructureObjectTemplate && !opened.isClosed {
			origin := opened.origin
			origin.IsClosed = opened.isClosed
			origins = append(origins, origin)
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
		store.opened[threadID-1].reserved = false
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

func (store *threadStore) ListPlanWakeups(_ context.Context, threadID int64) ([]domain.PlanWakeupRecord, error) {
	var out []domain.PlanWakeupRecord
	for idx := len(store.wakeups) - 1; idx >= 0; idx-- {
		wakeup := store.wakeups[idx]
		if store.wakeupCrew[wakeup.ID] == 0 {
			continue
		}
		if wakeup.ThreadID != threadID || (wakeup.State != string(domain.WakeupStateActive) && wakeup.State != string(domain.WakeupStateWithdrawn) && wakeup.State != string(domain.WakeupStateStopped)) {
			continue
		}
		out = append(out, domain.PlanWakeupRecord{
			ID: wakeup.ID, Body: wakeup.Body, FirstFireAt: wakeup.FirstFireAt, IntervalSeconds: wakeup.IntervalSeconds,
			Days: wakeup.Days, NextFireAt: wakeup.NextFireAt, Seats: wakeup.TargetSeats, State: domain.WakeupState(wakeup.State),
			PausedAt: wakeup.PausedAt, PausedBySeat: wakeup.PausedBySeat,
		})
	}
	return out, nil
}

func (store *threadStore) CreatePlanWakeups(_ context.Context, origin domain.CrewThreadOrigin, wakeups []domain.Wakeup) error {
	if store.wakeupCrew == nil {
		store.wakeupCrew = map[int64]int64{}
	}
	for _, wakeup := range wakeups {
		wakeup.ID = int64(len(store.wakeups) + 1)
		if wakeup.State == "" {
			wakeup.State = string(domain.WakeupStateActive)
		}
		store.wakeups = append(store.wakeups, wakeup)
		store.wakeupCrew[wakeup.ID] = origin.CrewID
	}
	return nil
}

func (store *threadStore) StopPlanWakeups(_ context.Context, wakeupIDs []int64, _ string, _ time.Time) error {
	for idx := range store.wakeups {
		if slices.Contains(wakeupIDs, store.wakeups[idx].ID) && store.wakeups[idx].State == string(domain.WakeupStateActive) {
			store.wakeups[idx].State = string(domain.WakeupStateStopped)
		}
	}
	return nil
}

func (store *threadStore) StopCrewThreadWakeups(_ context.Context, threadIDs []int64, _ string, _ time.Time) error {
	for idx := range store.wakeups {
		if store.wakeupCrew[store.wakeups[idx].ID] == 0 {
			continue
		}
		if slices.Contains(threadIDs, store.wakeups[idx].ThreadID) && store.wakeups[idx].State == string(domain.WakeupStateActive) {
			store.wakeups[idx].State = string(domain.WakeupStateStopped)
		}
	}
	return nil
}

func (store *threadStore) StopCrewWakeups(_ context.Context, crewID int64, _ string, _ time.Time) error {
	for idx := range store.wakeups {
		if store.wakeupCrew[store.wakeups[idx].ID] == crewID && store.wakeups[idx].State == string(domain.WakeupStateActive) {
			store.wakeups[idx].State = string(domain.WakeupStateStopped)
		}
	}
	return nil
}
