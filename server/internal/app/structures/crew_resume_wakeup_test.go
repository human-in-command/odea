package structures

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type resumeWakeupTestStore struct {
	*crewPauseTestStore
	seatSessions map[domain.SeatKey][]int64
}

func (s *resumeWakeupTestStore) ListSeatSessions(_ context.Context, _ int64) (map[domain.SeatKey][]int64, error) {
	return s.seatSessions, nil
}

func newResumeWakeupTestEnv(pausedAt *time.Time, absences []domain.CrewAbsence, mode domain.CrewMode) (*Service, *resumeWakeupTestStore) {
	base := &crewPauseTestStore{
		followedStore: followedStore{
			memoryStore: memoryStore{
				told: map[int64]string{},
			},
		},
		manualPausedAt:  pausedAt,
		availableLevels: map[domain.CognitiveLevel]bool{domain.CognitiveLevelStandard: true},
	}
	store := &resumeWakeupTestStore{
		crewPauseTestStore: base,
		seatSessions: map[domain.SeatKey][]int64{
			"top":  {5},
			"lead": {10},
		},
	}
	plan := domain.StructurePlan{
		Seats: []domain.Seat{
			{Key: "top"},
			{Key: "lead", Above: "top", Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelStandard}},
		},
	}
	store.records = []domain.StructureRecord{
		{ID: 1, OwnerUserID: 1, Name: "Core", LastVersion: 1, LastValidated: 1},
	}
	store.versions = map[int64][]domain.StructureVersion{
		1: {{StructureID: 1, Number: 1, Name: "Core", Plan: plan}},
	}
	store.crews = []domain.CrewAtWork{{
		Crew: domain.Crew{
			ID: 1, StructureID: 1, Version: 1, Name: "Core", Mode: mode,
			PausedAt: pausedAt,
		},
		Absences: absences,
		Held:     map[domain.SeatKey]int{"top": 1, "lead": 1},
	}}
	store.work = domain.CrewWork{
		CrewID: 1, StructureID: 1, Version: 1, Mode: mode,
		Situation: domain.CrewSituation{
			CrewID:   1,
			Owner:    1,
			Plan:     plan,
			Sessions: []domain.CrewSession{{Seat: "lead", Level: domain.CognitiveLevelStandard}},
			Absences: absences,
		},
	}
	svc := NewService(memoryTx{store: &base.memoryStore}, Stores{
		Structures: store, Versions: store, Documents: store, Crews: store, Locks: store,
		Seats: store, Loads: store, Changes: store, Callers: store, Owners: store,
		Threads: store, ThreadEntries: store, CrewDocuments: store,
		Agreements: &agreementStore{},
		Attention:  store, Works: store, Readable: store, Waiting: store,
		ReadyWaits: store, Places: store, Work: store, ThreadChanges: store,
		Occupants: store, Releases: store,
	}, store, fixedClock{})
	svc.SetCrewPauses(store, time.UTC)
	return svc, store
}

func TestResumeCrewWakeupSignals(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	topActor := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 5}
	wantLine := `Crew "Core" has resumed.`

	t.Run("paused to active by owner sends 1 signal to top seat", func(t *testing.T) {
		svc, store := newResumeWakeupTestEnv(&now, nil, domain.CrewBlocks)
		if _, err := svc.ResumeCrew(t.Context(), owner, 1, false); err != nil {
			t.Fatalf("ResumeCrew: %v", err)
		}
		if !strings.Contains(store.told[5], wantLine) || store.told[10] != "" {
			t.Fatalf("told = %+v, want only top seat (5) woken", store.told)
		}
	})

	t.Run("idempotent resume on already active crew sends 0 signals", func(t *testing.T) {
		svc, store := newResumeWakeupTestEnv(nil, nil, domain.CrewBlocks)
		if _, err := svc.ResumeCrew(t.Context(), owner, 1, false); err != nil {
			t.Fatalf("ResumeCrew: %v", err)
		}
		if len(store.told) != 0 {
			t.Fatalf("expected 0 signals on active crew, got %+v", store.told)
		}
	})

	t.Run("lifting manual pause while absence remains sends 0 signals", func(t *testing.T) {
		abs := []domain.CrewAbsence{{Seat: "lead", AbsentSince: now}}
		svc, store := newResumeWakeupTestEnv(&now, abs, domain.CrewBlocks)
		if _, err := svc.ResumeCrew(t.Context(), owner, 1, false); err != nil {
			t.Fatalf("ResumeCrew: %v", err)
		}
		if len(store.told) != 0 {
			t.Fatalf("expected 0 signals while still paused by absence, got %+v", store.told)
		}
	})

	t.Run("top seat resuming own crew sends 0 signals to itself", func(t *testing.T) {
		svc, store := newResumeWakeupTestEnv(&now, nil, domain.CrewBlocks)
		store.manualPausedSeat = "top"
		store.crews[0].PausedBySeat = "top"
		store.caller = domain.StructureCaller{Sessions: []int64{5}, CrewID: 1, Seat: "top"}
		if _, err := svc.ResumeCrew(t.Context(), topActor, 1, false); err != nil {
			t.Fatalf("ResumeCrew: %v", err)
		}
		if len(store.told) != 0 {
			t.Fatalf("expected 0 signals to calling top seat, got %+v", store.told)
		}
	})
}

func TestSwitchCrewModeAndDissolveWakeupSignals(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	wantLine := `Crew "Core" has resumed.`

	t.Run("block to observe on paused crew sends 1 signal", func(t *testing.T) {
		svc, store := newResumeWakeupTestEnv(&now, nil, domain.CrewBlocks)
		if _, err := svc.SwitchMode(t.Context(), owner, 1, domain.CrewObserves, "switch"); err != nil {
			t.Fatalf("SwitchMode: %v", err)
		}
		if !strings.Contains(store.told[5], wantLine) {
			t.Fatalf("expected resume signal on block->observe, got %+v", store.told)
		}
	})

	t.Run("block to observe on active crew sends 0 signals", func(t *testing.T) {
		svc, store := newResumeWakeupTestEnv(nil, nil, domain.CrewBlocks)
		if _, err := svc.SwitchMode(t.Context(), owner, 1, domain.CrewObserves, "switch"); err != nil {
			t.Fatalf("SwitchMode: %v", err)
		}
		if len(store.told) != 0 {
			t.Fatalf("expected 0 signals on active crew switch, got %+v", store.told)
		}
	})

	t.Run("dissolve on paused crew sends 0 resume signals", func(t *testing.T) {
		svc, store := newResumeWakeupTestEnv(&now, nil, domain.CrewBlocks)
		if _, err := svc.Remove(t.Context(), owner, 1, Decision{Reason: "done"}); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		for sid, msg := range store.told {
			if strings.Contains(msg, wantLine) {
				t.Fatalf("dissolve must never send resume signal, got told[%d]=%q", sid, msg)
			}
		}
	})
}

func TestSeatFollowerAutoResumeWakeupSignal(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	abs := []domain.CrewAbsence{{Seat: "lead", AbsentSince: now.Add(-time.Minute)}}
	_, store := newResumeWakeupTestEnv(nil, abs, domain.CrewBlocks)

	follower := NewSeatFollower(store, store, nil, nil, fixedClock{})
	follower.SetCrewPause(nil, store, store, time.UTC)
	if _, _, err := follower.reconcileCrewPause(t.Context(), store.work, map[int64]map[domain.CognitiveLevel]bool{}, map[int64]error{}); err != nil {
		t.Fatalf("reconcileCrewPause: %v", err)
	}
	if !strings.Contains(store.told[5], `Crew "Core" has resumed.`) {
		t.Fatalf("expected auto-resume wakeup signal to top seat, got %+v", store.told)
	}
}
