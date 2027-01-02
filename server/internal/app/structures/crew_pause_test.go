package structures

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type crewPauseTestStore struct {
	followedStore
	work             domain.CrewWork
	availableLevels  map[domain.CognitiveLevel]bool
	levelsErr        error
	alertedSeats     []domain.SeatKey
	alertThreadID    int64
	resumedWakeups   int
	missedToReport   []domain.MissedWakeupNotice
	manualPausedAt   *time.Time
	manualPausedSeat domain.SeatKey
	reminded         int
}

func (store *crewPauseTestStore) ListPendingAgreements(context.Context, int64) ([]domain.CrewAgreement, error) {
	return nil, nil
}

func (store *crewPauseTestStore) ReadCrewWork(context.Context, int64, domain.AskedGesture) (domain.CrewWork, bool, error) {
	return store.work, true, nil
}

func (store *crewPauseTestStore) RemindRequest(context.Context, int64, domain.AwaitedRequest, time.Time) (bool, error) {
	store.reminded++
	return true, nil
}

func (store *crewPauseTestStore) AvailableCognitiveLevels(context.Context, int64) (map[domain.CognitiveLevel]bool, error) {
	if store.levelsErr != nil {
		return nil, store.levelsErr
	}
	return store.availableLevels, nil
}

func (store *crewPauseTestStore) SetCrewManualPause(_ context.Context, crewID int64, pausedAt *time.Time, bySeat domain.SeatKey) error {
	store.manualPausedAt = pausedAt
	store.manualPausedSeat = bySeat
	for i := range store.crews {
		if store.crews[i].ID == crewID {
			store.crews[i].PausedAt = pausedAt
			store.crews[i].PausedBySeat = bySeat
		}
	}
	return nil
}

func (store *crewPauseTestStore) ClearCrewPause(_ context.Context, crewID int64) error {
	store.manualPausedAt = nil
	store.manualPausedSeat = ""
	for i := range store.crews {
		if store.crews[i].ID == crewID {
			store.crews[i].PausedAt = nil
			store.crews[i].PausedBySeat = ""
			store.crews[i].Absences = nil
		}
	}
	return nil
}

func (store *crewPauseTestStore) LiftCrewAbsences(_ context.Context, crewID int64, now time.Time) (bool, error) {
	lifted := false
	for i := range store.crews {
		if store.crews[i].ID == crewID {
			for j := range store.crews[i].Absences {
				if !store.crews[i].Absences[j].PauseLifted {
					store.crews[i].Absences[j].PauseLifted = true
					t := now
					store.crews[i].Absences[j].LiftedAt = &t
					lifted = true
				}
			}
		}
	}
	return lifted, nil
}

func (store *crewPauseTestStore) ApplyCrewAbsenceDiff(_ context.Context, _ int64, diff domain.CrewPauseDiff) ([]domain.SeatKey, bool, error) {
	hadUnlifted := slices.ContainsFunc(store.work.Situation.Absences, func(a domain.CrewAbsence) bool { return !a.PauseLifted })
	kept := domain.ApplyCrewPauseDiff(store.work.Situation.Absences, diff, nil, nil)
	store.work.Situation.Absences = kept
	var needAlert []domain.SeatKey
	hasUnliftedAfter := false
	for _, abs := range kept {
		if !abs.PauseLifted {
			hasUnliftedAfter = true
			if abs.AlertedAt == nil {
				needAlert = append(needAlert, abs.Seat)
			}
		}
	}
	resumedAuto := hadUnlifted && !hasUnliftedAfter && !store.work.Situation.PausedManually
	return needAlert, resumedAuto, nil
}

func (store *crewPauseTestStore) PostCrewPauseAlert(_ context.Context, _, _ int64, seats []domain.SeatKey, now time.Time) (int64, error) {
	if store.alertThreadID == 0 {
		return 0, nil
	}
	store.alertedSeats = append(store.alertedSeats, seats...)
	stampedAt := now.UTC()
	for i := range store.work.Situation.Absences {
		if slices.Contains(seats, store.work.Situation.Absences[i].Seat) {
			store.work.Situation.Absences[i].AlertedAt = &stampedAt
		}
	}
	return store.alertThreadID, nil
}

func (store *crewPauseTestStore) ResumeCrewOverdueWakeups(context.Context, int64, time.Time, *time.Location) ([]domain.MissedWakeupNotice, error) {
	store.resumedWakeups++
	out := store.missedToReport
	store.missedToReport = nil
	return out, nil
}

func TestSeatFollowerAutoPausesAlertsOnceSuspendsRequestsAndAutoResumesWithWakeups(t *testing.T) {
	now := fixedClock{}.Now()
	store := &crewPauseTestStore{
		followedStore: followedStore{
			followed: []domain.FollowedCrew{{ID: 7, Owner: 1}},
			requests: []domain.AwaitedRequest{{
				Request: domain.RequestFollowupRequest{MessageID: 50, ThreadID: 88, PostedAt: now.Add(-3 * time.Hour)},
				Wait:    domain.SeatWait{Seat: "lead", AskedAt: now.Add(-3 * time.Hour)},
				Holder:  domain.GestureActor{Lineage: 1, Hold: domain.SeatHold{CrewID: 7, Seat: "lead"}},
			}},
		},
		work: domain.CrewWork{
			CrewID: 7, StructureID: 5, Version: 1, Mode: domain.CrewBlocks,
			Situation: domain.CrewSituation{
				Owner: 1,
				Plan: domain.StructurePlan{
					Seats: []domain.Seat{
						{Key: "lead", Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelExpert}, AnswerWithin: domain.PlanDuration(time.Hour)},
						{Key: "expert", Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}, AnswerWithin: domain.PlanDuration(time.Hour)},
					},
				},
				Sessions: []domain.CrewSession{{Lineage: 1, Seat: "lead", CanAnswer: true}},
			},
		},
		availableLevels: map[domain.CognitiveLevel]bool{domain.CognitiveLevelStandard: true},
		alertThreadID:   88,
	}
	follower := NewSeatFollower(store, store, nil, store, fixedClock{})
	follower.SetCrewPause(nil, store, store, time.UTC)

	if _, err := follower.FollowSeatWaits(t.Context()); err != nil {
		t.Fatalf("first tick: %v", err)
	}
	if len(store.work.Situation.Absences) != 1 || store.work.Situation.Absences[0].Seat != "expert" || store.work.Situation.Absences[0].PauseLifted {
		t.Fatalf("absences = %+v, want unlifted expert", store.work.Situation.Absences)
	}
	if !slices.Equal(store.alertedSeats, []domain.SeatKey{"expert"}) {
		t.Fatalf("alerted = %v, want [expert]", store.alertedSeats)
	}
	if store.reminded != 0 || len(store.moved) != 0 {
		t.Fatalf("requests must be suspended on the same tick crew auto-pauses: reminded=%d moved=%v", store.reminded, store.moved)
	}

	if _, err := follower.FollowSeatWaits(t.Context()); err != nil {
		t.Fatalf("second tick: %v", err)
	}
	if len(store.alertedSeats) != 1 {
		t.Fatalf("owner alerted %d times for same absence, want 1", len(store.alertedSeats))
	}

	store.availableLevels[domain.CognitiveLevelExpert] = true
	store.missedToReport = []domain.MissedWakeupNotice{{ThreadID: 88, WakeupID: 3, Number: 2, MessageID: 901}}
	if _, err := follower.FollowSeatWaits(t.Context()); err != nil {
		t.Fatalf("resume tick: %v", err)
	}
	if len(store.work.Situation.Absences) != 0 {
		t.Fatalf("absences after auto-resume = %+v, want empty", store.work.Situation.Absences)
	}
	if store.resumedWakeups != 1 {
		t.Fatalf("resumedWakeups = %d, want 1", store.resumedWakeups)
	}
	if !slices.Contains(store.signals, "user_1 wakeup.stopped") || !slices.Contains(store.signals, "thread_88 wakeup.stopped") {
		t.Fatalf("signals = %v, want wakeup.stopped published on both user and thread", store.signals)
	}
}

func TestSeatFollowerIgnoresObserveModeCrewsForAutoPause(t *testing.T) {
	store := &crewPauseTestStore{
		followedStore: followedStore{
			followed: []domain.FollowedCrew{{ID: 7, Owner: 1}},
		},
		work: domain.CrewWork{
			CrewID: 7, StructureID: 5, Version: 1, Mode: domain.CrewObserves,
			Situation: domain.CrewSituation{
				Owner: 1,
				Plan: domain.StructurePlan{
					Seats: []domain.Seat{{Key: "expert", Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}}},
				},
			},
		},
		availableLevels: map[domain.CognitiveLevel]bool{},
		alertThreadID:   88,
	}
	follower := NewSeatFollower(store, store, nil, store, fixedClock{})
	follower.SetCrewPause(nil, store, store, time.UTC)

	if _, err := follower.FollowSeatWaits(t.Context()); err != nil {
		t.Fatalf("observe tick: %v", err)
	}
	if len(store.work.Situation.Absences) != 0 || len(store.alertedSeats) != 0 {
		t.Fatalf("observe crew must never auto-pause or alert: absences=%+v alerted=%v", store.work.Situation.Absences, store.alertedSeats)
	}
}

func TestSeatFollowerSkipsPauseOnLevelReadFailure(t *testing.T) {
	store := &crewPauseTestStore{
		followedStore: followedStore{
			followed: []domain.FollowedCrew{{ID: 7, Owner: 1}},
		},
		work: domain.CrewWork{
			CrewID: 7, StructureID: 5, Version: 1, Mode: domain.CrewBlocks,
			Situation: domain.CrewSituation{
				Owner: 1,
				Plan: domain.StructurePlan{
					Seats: []domain.Seat{{Key: "expert", Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}}},
				},
			},
		},
		levelsErr: errors.New("quota store down"),
	}
	follower := NewSeatFollower(store, store, nil, store, fixedClock{})
	follower.SetCrewPause(nil, store, store, time.UTC)

	if _, err := follower.FollowSeatWaits(t.Context()); err == nil {
		t.Fatal("expected error when level read fails")
	}
	if len(store.work.Situation.Absences) != 0 {
		t.Fatalf("read failure must not auto-pause crew: %+v", store.work.Situation.Absences)
	}
}

func TestManualPauseAndResumeCrewAuthorityLiftAbsenceAndIdempotence(t *testing.T) {
	plan := domain.StructurePlan{
		Seats: []domain.Seat{
			{Key: "top", Name: "Top", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert}},
			{Key: "lead", Name: "Lead", Above: "top", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert}},
			{Key: "dev", Name: "Dev", Above: "lead", Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}},
		},
	}
	store := &crewPauseTestStore{}
	store.records = []domain.StructureRecord{
		{ID: 1, OwnerUserID: 1, Name: "Core", LastVersion: 1, LastValidated: 1},
	}
	store.versions = map[int64][]domain.StructureVersion{
		1: {{StructureID: 1, Number: 1, Name: "Core", Plan: plan}},
	}
	store.crews = []domain.CrewAtWork{{
		Crew: domain.Crew{ID: 1, StructureID: 1, Version: 1, Name: "Team", Mode: domain.CrewBlocks},
		Held: map[domain.SeatKey]int{"top": 1, "lead": 1},
	}}
	svc := NewService(memoryTx{store: &store.memoryStore}, Stores{
		Structures: store, Versions: store, Documents: store, Crews: store, Locks: store,
		Seats: store, Loads: store, Changes: store, Callers: store, Owners: store,
		Threads: store, ThreadEntries: store, CrewDocuments: store,
		Agreements: &agreementStore{},
		Attention:  store, Works: store, Readable: store, Waiting: store,
		ReadyWaits: store, Places: store, Work: store, ThreadChanges: store,
		Occupants: store, Releases: store,
	}, store, fixedClock{})
	svc.SetCrewPauses(store, time.UTC)

	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	topActor := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 5}
	leadActor := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 10}
	devActor := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 20}

	store.caller = domain.StructureCaller{Sessions: []int64{20}, CrewID: 1, Seat: "dev"}
	if _, err := svc.PauseCrew(t.Context(), devActor, 1); err == nil {
		t.Fatal("leaf seat must not pause crew")
	}
	store.caller = domain.StructureCaller{Sessions: []int64{10}, CrewID: 1, Seat: "lead"}
	if _, err := svc.PauseCrew(t.Context(), leadActor, 1); err == nil {
		t.Fatal("intermediate seat must not pause entire crew")
	}

	store.caller = domain.StructureCaller{Sessions: []int64{5}, CrewID: 1, Seat: "top"}
	if _, err := svc.PauseCrew(t.Context(), topActor, 1); err != nil {
		t.Fatalf("top seat pause crew: %v", err)
	}
	if store.manualPausedAt == nil || store.manualPausedSeat != "top" {
		t.Fatalf("manual pause state = (%v, %q), want set by top", store.manualPausedAt, store.manualPausedSeat)
	}

	if _, err := svc.ResumeCrew(t.Context(), topActor, 1, false); err != nil {
		t.Fatalf("top seat resume own pause: %v", err)
	}
	if store.manualPausedAt != nil || store.resumedWakeups != 1 {
		t.Fatalf("after top seat resume: pausedAt=%v resumedWakeups=%d", store.manualPausedAt, store.resumedWakeups)
	}

	if _, err := svc.ResumeCrew(t.Context(), owner, 1, false); err != nil {
		t.Fatalf("idempotent resume on active crew: %v", err)
	}
	if store.resumedWakeups != 1 {
		t.Fatalf("idempotent resume must not call ResumeCrewOverdueWakeups: got %d, want 1", store.resumedWakeups)
	}

	if _, err := svc.PauseCrew(t.Context(), owner, 1); err != nil {
		t.Fatalf("owner pause crew: %v", err)
	}
	if _, err := svc.ResumeCrew(t.Context(), topActor, 1, false); err == nil {
		t.Fatal("top seat must not resume crew paused by owner")
	}
	if _, err := svc.ResumeCrew(t.Context(), owner, 1, false); err != nil {
		t.Fatalf("owner resume own pause: %v", err)
	}
	if store.resumedWakeups != 2 {
		t.Fatalf("resumedWakeups = %d, want 2", store.resumedWakeups)
	}

	store.crews[0].Absences = []domain.CrewAbsence{{Seat: "dev", AbsentSince: fixedClock{}.Now()}}
	if _, err := svc.ResumeCrew(t.Context(), topActor, 1, true); err == nil {
		t.Fatal("agent passing lift_absence=true must be refused")
	}
	if _, err := svc.ResumeCrew(t.Context(), topActor, 1, false); err == nil {
		t.Fatal("agent must not lift auto-pause on missing level")
	}
	if _, err := svc.ResumeCrew(t.Context(), owner, 1, false); err != nil {
		t.Fatalf("owner resume lift_absence=false: %v", err)
	}
	if store.crews[0].Absences[0].PauseLifted || store.resumedWakeups != 2 {
		t.Fatalf("lift_absence=false must keep auto-pause intact: absence=%+v resumedWakeups=%d", store.crews[0].Absences[0], store.resumedWakeups)
	}
	if _, err := svc.ResumeCrew(t.Context(), owner, 1, true); err != nil {
		t.Fatalf("owner lift auto-pause with lift_absence=true: %v", err)
	}
	if !store.crews[0].Absences[0].PauseLifted || store.resumedWakeups != 3 {
		t.Fatalf("after owner lift: absence=%+v resumedWakeups=%d", store.crews[0].Absences[0], store.resumedWakeups)
	}

	if _, err := svc.PauseCrew(t.Context(), topActor, 1); err != nil {
		t.Fatalf("top seat pause before owner takeover: %v", err)
	}
	if _, err := svc.PauseCrew(t.Context(), owner, 1); err != nil {
		t.Fatalf("owner pause over agent pause: %v", err)
	}
	if store.manualPausedSeat != "" {
		t.Fatalf("owner pause over agent pause kept paused_by_seat=%q", store.manualPausedSeat)
	}
	if _, err := svc.ResumeCrew(t.Context(), topActor, 1, false); err == nil {
		t.Fatal("agent must not resume crew after owner took over the pause")
	}

	store.missedToReport = []domain.MissedWakeupNotice{{ThreadID: 88, WakeupID: 9, Number: 4, MessageID: 950}}
	if _, err := svc.SwitchMode(t.Context(), owner, 1, domain.CrewObserves, "pause off via observe"); err != nil {
		t.Fatalf("SwitchMode block->observe on paused crew: %v", err)
	}
	if store.crews[0].PausedAt != nil || len(store.crews[0].Absences) != 0 || store.resumedWakeups != 4 {
		t.Fatalf("after switch to observe: pausedAt=%v absences=%+v resumedWakeups=%d", store.crews[0].PausedAt, store.crews[0].Absences, store.resumedWakeups)
	}
	if _, err := svc.PauseCrew(t.Context(), owner, 1); err == nil {
		t.Fatal("PauseCrew must be refused in observe mode")
	}

	if _, err := svc.SwitchMode(t.Context(), owner, 1, domain.CrewBlocks, "back to block"); err != nil {
		t.Fatalf("SwitchMode observe->block: %v", err)
	}
	if _, err := svc.PauseCrew(t.Context(), owner, 1); err != nil {
		t.Fatalf("pause before remove: %v", err)
	}
	store.missedToReport = []domain.MissedWakeupNotice{{ThreadID: 88, WakeupID: 10, Number: 5, MessageID: 951}}
	if _, err := svc.Remove(t.Context(), owner, 1, Decision{Reason: "done", IsAppliedNow: true}); err != nil {
		t.Fatalf("Remove paused crew: %v", err)
	}
	if store.resumedWakeups != 5 {
		t.Fatalf("Remove paused crew resumedWakeups = %d, want 5", store.resumedWakeups)
	}
}
