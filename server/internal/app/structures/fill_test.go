package structures

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type authenticatedThreadReader struct {
	subject string
}

func (reader authenticatedThreadReader) CanReadThread(_ context.Context, actor domain.Actor, _ int64) (bool, error) {
	return actor.IsAuthenticated(), nil
}

func (reader authenticatedThreadReader) LoadThread(_ context.Context, _ int64) (domain.Thread, error) {
	return domain.Thread{Subject: reader.subject}, nil
}

type fakeCrewFiller struct {
	repo     string
	machines []domain.ReinforcementMachine
	holders  map[domain.SeatKey][]domain.ReinforcementHolder
	nextID   int64
	calls    []domain.ReinforcementLaunchRequest
	failSeat map[domain.SeatKey]error
	store    *memoryStore
}

func (filler *fakeCrewFiller) ReadReinforcementSources(_ context.Context, _, _ int64, seat domain.SeatKey) (string, []domain.ReinforcementHolder, []domain.ReinforcementMachine, error) {
	return filler.repo, filler.holders[seat], filler.machines, nil
}

func (filler *fakeCrewFiller) LaunchSeatReinforcement(_ context.Context, req domain.ReinforcementLaunchRequest) (int64, error) {
	filler.calls = append(filler.calls, req)
	if err := filler.failSeat[req.Seat]; err != nil {
		return 0, err
	}
	filler.nextID++
	if filler.store != nil {
		for index := range filler.store.crews {
			if filler.store.crews[index].ID == req.CrewID {
				if filler.store.crews[index].Held == nil {
					filler.store.crews[index].Held = map[domain.SeatKey]int{}
				}
				filler.store.crews[index].Held[req.Seat]++
			}
		}
	}
	return filler.nextID, nil
}

type fillWorkStore struct {
	*agreementStore
	paused         bool
	waitingRemoval bool
}

func (store *fillWorkStore) ReadCrewWork(_ context.Context, crewID int64, _ domain.AskedGesture) (domain.CrewWork, bool, error) {
	for _, crew := range store.crews {
		if crew.ID != crewID || crew.RemovedAt != nil {
			continue
		}
		versions := store.versions[crew.StructureID]
		var version domain.StructureVersion
		for _, candidate := range versions {
			if candidate.Number == crew.Version {
				version = candidate
			}
		}
		var sessions []domain.CrewSession
		for seatKey, count := range crew.Held {
			for idx := 0; idx < count; idx++ {
				sessions = append(sessions, domain.CrewSession{Seat: seatKey})
			}
		}
		return domain.CrewWork{
			CrewID:         crew.ID,
			StructureID:    crew.StructureID,
			Version:        crew.Version,
			Mode:           crew.Mode,
			IsValidated:    version.State() == domain.StructureVersionValidated,
			WaitingRemoval: store.waitingRemoval,
			Situation: domain.CrewSituation{
				CrewID:         crew.ID,
				Owner:          alice.UserID,
				Plan:           version.Plan,
				Sessions:       sessions,
				Absences:       crew.Absences,
				PausedManually: store.paused || crew.PausedAt != nil,
			},
		}, true, nil
	}
	return domain.CrewWork{}, false, nil
}

func newFillBench() (*Service, *memoryStore, *fakeCrewFiller, *fillWorkStore) {
	service, store := newBench()
	seenAt := fixedClock{}.Now()
	filler := &fakeCrewFiller{
		repo: "shop-repo",
		machines: []domain.ReinforcementMachine{{
			MachineID:       1,
			MachineName:     "nomade",
			ConnectorSeenAt: &seenAt,
			DeclaredRepos:   []string{"shop-repo"},
		}},
		failSeat: map[domain.SeatKey]error{},
		store:    store,
	}
	works := &fillWorkStore{agreementStore: &agreementStore{memoryStore: store}}
	service.works = works
	service.SetCrewFiller(filler, filler)
	return service, store, filler, works
}

func hierarchyDraft() Draft {
	underOne := 1
	return Draft{
		Name: "Engineering", Purpose: "Ship safely", Reason: "Initial plan",
		Plan: domain.StructurePlan{
			Seats: []domain.Seat{
				{Key: "worker", Name: "Worker", Above: "lead", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelMax}, HeldBy: domain.PlanCount{AtMost: 2}, AnswerWithin: domain.SeatAnswerWithinDefault, SessionsEnd: domain.SeatSessionEndsWhenDelivered},
				{Key: "lead", Name: "Lead", Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelExpert}, HeldBy: domain.PlanCount{AtMost: 1}, SessionsUnder: &underOne, AnswerWithin: domain.SeatAnswerWithinDefault, SessionsEnd: domain.SeatSessionEndsWhenStopped},
				{Key: "extra", Name: "Extra", Above: "lead", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert}, HeldBy: domain.PlanCount{AtMost: 1}, AnswerWithin: domain.SeatAnswerWithinDefault, SessionsEnd: domain.SeatSessionEndsWhenStopped},
			},
			Threads: []domain.PlanThread{{
				Key: "team", Name: "Team", Goal: "Coordinate",
				Participants: []domain.PlanParticipant{
					{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent},
					{Party: domain.PlanPartySeat, Seat: "lead", Entry: domain.PlanParticipantPresent},
					{Party: domain.PlanPartySeat, Seat: "worker", Entry: domain.PlanParticipantPresent},
					{Party: domain.PlanPartySeat, Seat: "extra", Entry: domain.PlanParticipantPresent},
				},
				End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever},
			}},
		},
	}
}

func TestInstallAutoFillsTopDownObserveAndLimits(t *testing.T) {
	service, _, filler, _ := newFillBench()
	ctx := context.Background()
	structureID := created(t, service, alice, hierarchyDraft())

	view, err := service.Install(ctx, alice, CrewSetup{
		StructureID: structureID, Version: 1, Name: "Core", Mode: domain.CrewObserves,
	})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if view.Fill == nil || len(view.Fill.Seats) != 3 {
		t.Fatalf("Fill = %+v, want 3 seats", view.Fill)
	}
	order := []domain.SeatKey{view.Fill.Seats[0].Seat, view.Fill.Seats[1].Seat, view.Fill.Seats[2].Seat}
	if !slices.Equal(order, []domain.SeatKey{"lead", "worker", "extra"}) {
		t.Fatalf("fill order = %v, want [lead worker extra]", order)
	}
	if view.Fill.Seats[0].Status != domain.CrewFillLaunched || view.Fill.Seats[1].Status != domain.CrewFillLaunched {
		t.Fatalf("lead and when_delivered worker should launch: %+v", view.Fill.Seats)
	}
	if view.Fill.Seats[2].Status != domain.CrewFillFailed || view.Fill.Seats[2].Reason != domain.CrewFillNoPlace {
		t.Fatalf("extra seat under sessions_under=1 should fail with no_place: %+v", view.Fill.Seats[2])
	}
	if len(filler.calls) != 2 {
		t.Fatalf("launcher calls = %d, want 2", len(filler.calls))
	}
	for _, call := range filler.calls {
		if call.Reinforcement.Origin.Constraint != string(domain.SeatConstraintHeldBy) || call.Reinforcement.CallingRequestID != nil {
			t.Errorf("launch origin = %+v, want held_by and nil calling_request_id", call.Reinforcement)
		}
		if call.Brief != domain.CrewFillBriefText {
			t.Errorf("brief = %q", call.Brief)
		}
	}
	if filler.calls[1].Level != domain.CognitiveLevelStandard {
		t.Errorf("worker level = %q, want standard (max capped)", filler.calls[1].Level)
	}
	if len(view.Crews) != 1 || view.Crews[0].EmptySeats != 1 {
		t.Errorf("EmptySeats = %+v, want 1 (extra stayed empty)", view.Crews)
	}
}

func TestAgentDraftInstallStaysEmptyWhileValidatedAutoFills(t *testing.T) {
	service, _, filler, _ := newFillBench()
	ctx := context.Background()
	structureID := created(t, service, helper, supportDraft())

	draftSheet, err := service.InstallForAgent(ctx, helper, CrewSetup{
		StructureID: structureID, Version: 1, Name: "DraftCrew",
	})
	if err != nil {
		t.Fatalf("agent draft install: %v", err)
	}
	if len(filler.calls) != 0 || draftSheet.Fill != nil {
		t.Fatalf("agent draft must install empty: calls=%d fill=%+v", len(filler.calls), draftSheet.Fill)
	}

	if _, err := service.Validate(ctx, alice, structureID, 1, 0, Decision{Reason: "Ready"}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	validSheet, err := service.InstallForAgent(ctx, helper, CrewSetup{
		StructureID: structureID, Version: 1, Name: "ValidatedCrew",
	})
	if err != nil {
		t.Fatalf("agent validated install: %v", err)
	}
	if len(filler.calls) != 1 || validSheet.Fill == nil || len(validSheet.Fill.Seats) != 1 || validSheet.Fill.Seats[0].Status != domain.CrewFillLaunched {
		t.Fatalf("agent validated install should auto-fill: calls=%d fill=%+v", len(filler.calls), validSheet.Fill)
	}
}

func TestAcceptInstallRequestAutoFillsAndPartialFailuresContinue(t *testing.T) {
	service, _, filler, _ := newFillBench()
	ctx := context.Background()
	draft := Draft{
		Name: "Mixed", Purpose: "Test partial", Reason: "Initial",
		Plan: domain.StructurePlan{
			Seats: []domain.Seat{
				{Key: "boss", Name: "Boss", Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelMax, Highest: domain.CognitiveLevelMax}, HeldBy: domain.PlanCount{AtMost: 1}, AnswerWithin: domain.SeatAnswerWithinDefault, SessionsEnd: domain.SeatSessionEndsWhenStopped},
				{Key: "dev", Name: "Dev", Above: "boss", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert}, HeldBy: domain.PlanCount{AtMost: 1}, AnswerWithin: domain.SeatAnswerWithinDefault, SessionsEnd: domain.SeatSessionEndsWhenStopped},
				{Key: "qa", Name: "QA", Above: "boss", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert}, HeldBy: domain.PlanCount{AtMost: 1}, AnswerWithin: domain.SeatAnswerWithinDefault, SessionsEnd: domain.SeatSessionEndsWhenStopped},
			},
			Threads: []domain.PlanThread{{
				Key: "team", Name: "Team", Goal: "Coordinate",
				Participants: []domain.PlanParticipant{
					{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent},
					{Party: domain.PlanPartySeat, Seat: "boss", Entry: domain.PlanParticipantPresent},
					{Party: domain.PlanPartySeat, Seat: "dev", Entry: domain.PlanParticipantPresent},
					{Party: domain.PlanPartySeat, Seat: "qa", Entry: domain.PlanParticipantPresent},
				},
				End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever},
			}},
		},
	}
	structureID := created(t, service, alice, draft)
	asked, err := service.Install(ctx, helper, CrewSetup{
		StructureID: structureID, Version: 1, Name: "HeldBackCrew", Mode: domain.CrewObserves, Reason: "Please install",
	})
	if err != nil || asked.Request == nil {
		t.Fatalf("expected pending request: %+v, %v", asked.Request, err)
	}
	filler.failSeat["dev"] = domain.Conflict(apiv3.CodeAccountExhausted, "no credit", "wait")

	accepted, err := service.Accept(ctx, alice, asked.Request.ID, Decision{Reason: "Approved"})
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	if accepted.Fill == nil || len(accepted.Fill.Seats) != 3 {
		t.Fatalf("Accept Fill = %+v", accepted.Fill)
	}
	if accepted.Fill.Seats[0].Reason != domain.CrewFillLevelMax {
		t.Errorf("boss reason = %q, want level_max", accepted.Fill.Seats[0].Reason)
	}
	if accepted.Fill.Seats[1].Reason != domain.CrewFillNoAgent {
		t.Errorf("dev reason = %q, want no_agent", accepted.Fill.Seats[1].Reason)
	}
	if accepted.Fill.Seats[2].Status != domain.CrewFillLaunched {
		t.Errorf("qa should still launch despite boss and dev failing: %+v", accepted.Fill.Seats[2])
	}

	delete(filler.failSeat, "dev")
	retried, err := service.FillCrew(ctx, alice, accepted.Fill.CrewID)
	if err != nil {
		t.Fatalf("FillCrew retry: %v", err)
	}
	if retried.Fill == nil || len(retried.Fill.Seats) != 2 {
		t.Fatalf("retry should attempt only the 2 empty seats: %+v", retried.Fill)
	}
	if retried.Fill.Seats[1].Seat != "dev" || retried.Fill.Seats[1].Status != domain.CrewFillLaunched {
		t.Errorf("dev retry = %+v, want launched", retried.Fill.Seats[1])
	}
}

func TestFillCrewGuardsPausedNonOwnerAndConcurrentRace(t *testing.T) {
	service, store, filler, _ := newFillBench()
	ctx := context.Background()
	structureID := created(t, service, helper, supportDraft())
	if _, err := service.InstallForAgent(ctx, helper, CrewSetup{StructureID: structureID, Version: 1, Name: "Empty"}); err != nil {
		t.Fatalf("install: %v", err)
	}
	crewID := store.crews[0].ID

	if _, err := service.FillCrew(ctx, helper, crewID); err == nil {
		t.Fatal("non-owner FillCrew must fail")
	}
	if _, err := service.FillCrew(ctx, alice, 9999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown crew FillCrew = %v, want ErrNotFound", err)
	}

	now := fixedClock{}.Now()
	store.crews[0].PausedAt = &now
	_, err := service.FillCrew(ctx, alice, crewID)
	wantRefusal(t, "manually paused crew fill", err, apiv3.CodeStructureRefuses)

	store.crews[0].PausedAt = nil
	store.crews[0].Absences = []domain.CrewAbsence{{Seat: "desk", PauseLifted: false}}
	_, err = service.FillCrew(ctx, alice, crewID)
	wantRefusal(t, "auto-paused crew fill", err, apiv3.CodeStructureRefuses)

	store.crews[0].Absences = nil
	store.seat(crewID, "desk", 99)
	if _, err := service.Remove(ctx, alice, crewID, Decision{}); err != nil {
		t.Fatalf("schedule waiting removal: %v", err)
	}
	_, err = service.FillCrew(ctx, alice, crewID)
	wantRefusal(t, "waiting removal crew fill", err, apiv3.CodeStructureRefuses)
	if !errors.Is(err, domain.ErrCrewFillWaitingRemoval) {
		t.Fatalf("waiting removal fill cause = %v, want ErrCrewFillWaitingRemoval", err)
	}
	if _, err := service.CancelWaiting(ctx, alice, crewID); err != nil {
		t.Fatalf("cancel waiting removal: %v", err)
	}
	store.crews[0].Held = map[domain.SeatKey]int{}
	store.seatPlaces = nil
	store.seated = nil

	filler.failSeat["desk"] = domain.ErrCrewFillWaitingRemoval
	_, err = service.FillCrew(ctx, alice, crewID)
	wantRefusal(t, "concurrent waiting removal fill", err, apiv3.CodeStructureRefuses)
	if !errors.Is(err, domain.ErrCrewFillWaitingRemoval) {
		t.Fatalf("concurrent waiting removal cause = %v, want ErrCrewFillWaitingRemoval", err)
	}

	filler.failSeat["desk"] = domain.ErrCrewFillNotNeeded
	concurrent, err := service.FillCrew(ctx, alice, crewID)
	if err != nil {
		t.Fatalf("concurrent race FillCrew = %v", err)
	}
	if concurrent.Fill == nil || len(concurrent.Fill.Seats) != 0 {
		t.Fatalf("concurrently taken seat must be skipped cleanly: %+v", concurrent.Fill)
	}
}

func TestEmptySeatsUsesCrewFollowedVersionNotNewerDraft(t *testing.T) {
	service, store, _, _ := newFillBench()
	ctx := context.Background()
	structureID := created(t, service, alice, supportDraft())
	if _, err := service.Validate(ctx, alice, structureID, 1, 0, Decision{Reason: "V1"}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	installed, err := service.Install(ctx, alice, CrewSetup{StructureID: structureID, Version: 1, Name: "V1Crew", Mode: domain.CrewObserves})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if installed.Crews[0].EmptySeats != 0 {
		t.Fatalf("V1Crew EmptySeats = %d, want 0", installed.Crews[0].EmptySeats)
	}
	newer := twoSeatDraft("Add billing")
	if _, err := service.Save(ctx, alice, structureID, 1, newer, false); err != nil {
		t.Fatalf("save v2 draft: %v", err)
	}
	readView, err := service.Read(ctx, alice, structureID)
	if err != nil {
		t.Fatalf("read v2 draft: %v", err)
	}
	if readView.Version.Number != 2 || len(readView.Crews) != 1 || readView.Crews[0].Version != 1 {
		t.Fatalf("expected v2 view with crew on v1: version=%d crews=%+v", readView.Version.Number, readView.Crews)
	}
	if readView.Crews[0].EmptySeats != 0 {
		t.Fatalf("EmptySeats = %d, want 0 (computed on followed v1, not v2 draft)", readView.Crews[0].EmptySeats)
	}
	store.crews[0].Held = map[domain.SeatKey]int{}
	readEmpty, err := service.Read(ctx, alice, structureID)
	if err != nil || readEmpty.Crews[0].EmptySeats != 1 {
		t.Fatalf("EmptySeats when v1 desk empty = %d, want 1 (not 2 from v2 draft), err=%v", readEmpty.Crews[0].EmptySeats, err)
	}
}

func TestFillCrewPreservesAttentionThreadDetailsForAuthenticatedOwner(t *testing.T) {
	service, store, _, _ := newFillBench()
	service.readable = authenticatedThreadReader{subject: "Launch plan"}
	ctx := context.Background()
	structureID := created(t, service, helper, supportDraft())
	if _, err := service.InstallForAgent(ctx, helper, CrewSetup{StructureID: structureID, Version: 1, Name: "DraftCrew"}); err != nil {
		t.Fatalf("install: %v", err)
	}
	crewID := store.crews[0].ID
	store.awaited.Holds = []domain.SeatHold{{Seat: "desk"}}
	store.awaited.Requests = []domain.AttentionRequest{{
		MessageID: 9,
		ThreadID:  12,
		Seat:      "desk",
		At:        fixedClock{}.Now().Add(-1000 * time.Hour),
	}}

	view, err := service.FillCrew(ctx, alice, crewID)
	if err != nil {
		t.Fatalf("FillCrew: %v", err)
	}
	if len(view.Attention) != 1 {
		t.Fatalf("Attention = %+v, want 1 item", view.Attention)
	}
	got := view.Attention[0]
	if got.ThreadID != 12 || got.ThreadSubject != "Launch plan" || got.MessageID != 9 {
		t.Fatalf("FillCrew stripped attention thread details: %+v", got)
	}
}

func TestFillCrewWithoutProjectReturnsNoProjectAndUndeclaredReturnsNoMachine(t *testing.T) {
	service, store, filler, _ := newFillBench()
	ctx := context.Background()
	structureID := created(t, service, alice, supportDraft())

	filler.repo = ""
	filler.holders = nil
	installed, err := service.Install(ctx, alice, CrewSetup{
		StructureID: structureID, Version: 1, Name: "NoProjectCrew", Mode: domain.CrewObserves,
	})
	if err != nil {
		t.Fatalf("Install without project: %v", err)
	}
	if len(filler.calls) != 0 {
		t.Fatalf("no-project crew must queue 0 actions, got %d", len(filler.calls))
	}
	if installed.Fill == nil || len(installed.Fill.Seats) != 1 ||
		installed.Fill.Seats[0].Status != domain.CrewFillFailed ||
		installed.Fill.Seats[0].Reason != domain.CrewFillNoProject {
		t.Fatalf("no-project fill = %+v, want failed/no_project", installed.Fill)
	}
	rendered := domain.RenderStructureInstalled(domain.StructureSheet{
		Record:    installed.Record,
		Version:   installed.Version,
		Installed: &store.crews[0].Crew,
		Fill:      installed.Fill,
	})
	if !strings.Contains(rendered, "no project chosen for this crew") {
		t.Fatalf("rendered CLI summary missing no_project label:\n%s", rendered)
	}

	filler.repo = "undeclared-repo"
	retried, err := service.FillCrew(ctx, alice, store.crews[0].ID)
	if err != nil {
		t.Fatalf("FillCrew with undeclared repo: %v", err)
	}
	if len(filler.calls) != 0 {
		t.Fatalf("undeclared repo crew must queue 0 actions, got %d", len(filler.calls))
	}
	if retried.Fill == nil || len(retried.Fill.Seats) != 1 ||
		retried.Fill.Seats[0].Status != domain.CrewFillFailed ||
		retried.Fill.Seats[0].Reason != domain.CrewFillNoMachine {
		t.Fatalf("undeclared repo fill = %+v, want failed/no_machine", retried.Fill)
	}
}
