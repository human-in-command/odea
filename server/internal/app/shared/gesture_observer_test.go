package shared

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

var observedAt = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

type fixedClock struct{ ports.Clock }

func (fixedClock) Now() time.Time { return observedAt }

type directTx struct{ ports.TxManager }

func (directTx) WithinTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type fakeObservations struct {
	around   domain.GestureSurroundings
	works    map[int64]domain.CrewWork
	failure  error
	unread   error
	planless error
	recorded []domain.StructureObservation
}

func (store *fakeObservations) ReadGestureSurroundings(context.Context, domain.AskedGesture) (domain.GestureSurroundings, error) {
	return store.around, store.unread
}

func (store *fakeObservations) ReadCrewWork(_ context.Context, crewID int64, _ domain.AskedGesture) (domain.CrewWork, bool, error) {
	work, isWorking := store.works[crewID]
	return work, isWorking, store.planless
}

func (store *fakeObservations) RecordObservations(_ context.Context, observations []domain.StructureObservation) error {
	store.recorded = append(store.recorded, observations...)
	return store.failure
}

type fakeCrewThreads struct {
	crewThreadReader
	origin     domain.CrewThreadOrigin
	answers    []domain.CrewAnswer
	unanswered error
}

func (threads fakeCrewThreads) ListThreadAnswers(context.Context, int64, int64) ([]domain.CrewAnswer, error) {
	return threads.answers, threads.unanswered
}

func (threads fakeCrewThreads) FindCrewThread(context.Context, int64) (domain.CrewThreadOrigin, bool, error) {
	return threads.origin, threads.origin.CrewID != 0, nil
}

func seatedActor() domain.GestureActor {
	return domain.GestureActor{
		Asked: domain.RecordedActor{Agent: 1, Session: 2}, Session: 2, Account: 7, Lineage: 3,
		Hold: domain.SeatHold{CrewID: 40, Seat: "desk"},
	}
}

func observationsOfOneCrew() *fakeObservations {
	return &fakeObservations{
		around: domain.GestureSurroundings{Asked: []domain.GestureActor{seatedActor()}, Present: []domain.GestureActor{seatedActor()}, Opener: seatedActor()},
		works: map[int64]domain.CrewWork{40: {CrewID: 40, StructureID: 4, Version: 2, Situation: domain.CrewSituation{
			Owner: 7, Plan: domain.StructurePlan{
				Seats:   []domain.Seat{{Key: "desk"}},
				Threads: []domain.PlanThread{{Key: "daily", End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever}}},
			},
		}}},
	}
}

func closing() domain.AskedGesture {
	return domain.AskedGesture{Kind: domain.StructureGestureCloseThread, Thread: 9, By: domain.RecordedActor{Agent: 1, Session: 2}}
}

func judge(store *fakeObservations, threads crewThreadReader, asked domain.AskedGesture) (string, error) {
	var log bytes.Buffer
	service := NewGestureObserver(directTx{}, store, fixedClock{}, slog.New(slog.NewTextHandler(&log, nil)))
	if threads != nil {
		service.SetCrewThreads(threads)
	}
	_, err := MakeGesture(context.Background(), service, domain.KeptGesture{}, asked,
		func(ctx context.Context, _ domain.Actor, asked domain.AskedGesture) (bool, error) {
			return true, service.ObserveGesture(ctx, asked)
		})
	return log.String(), err
}

func observe(t *testing.T, store *fakeObservations, threads crewThreadReader, asked domain.AskedGesture) string {
	t.Helper()
	log, err := judge(store, threads, asked)
	if err != nil {
		t.Errorf("a %s is stopped: %v", asked.Kind, err)
	}
	return log
}

func blockingCrew() *fakeObservations {
	store := observationsOfOneCrew()
	work := store.works[40]
	work.Mode = domain.CrewBlocks
	store.works[40] = work
	return store
}

func standingThread() fakeCrewThreads {
	return fakeCrewThreads{origin: domain.CrewThreadOrigin{
		ThreadID: 9, CrewID: 40, Kind: domain.StructureObjectThread, Key: "daily", End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever},
	}}
}

func TestAGestureOfACrewIsRecordedWithItsAuthor(t *testing.T) {
	store := observationsOfOneCrew()
	if log := observe(t, store, nil, closing()); len(store.recorded) != 1 || log != "" {
		t.Fatalf("recorded %+v, log %q", store.recorded, log)
	}
	got := store.recorded[0]
	if got.CrewID != 40 || got.Version != 2 || got.AuthorSeat != "desk" || got.Verdict != domain.StructureVerdictYes || !got.At.Equal(observedAt) {
		t.Errorf("recorded %+v", got)
	}
}

func TestWithoutACrewNothingIsRecorded(t *testing.T) {
	stranger := seatedActor()
	stranger.Hold = domain.SeatHold{}
	store := observationsOfOneCrew()
	store.around = domain.GestureSurroundings{Asked: []domain.GestureActor{stranger}, Present: []domain.GestureActor{stranger}, Opener: stranger}
	if observe(t, store, nil, closing()); len(store.recorded) != 0 {
		t.Errorf("recorded %+v without a crew", store.recorded)
	}
	removed := observationsOfOneCrew()
	removed.works = nil
	if observe(t, removed, nil, closing()); len(removed.recorded) != 0 {
		t.Errorf("recorded %+v for a removed crew", removed.recorded)
	}
}

func TestAFailedObservationIsLoggedAndStopsNothing(t *testing.T) {
	store := observationsOfOneCrew()
	store.failure = errors.New("no room left")
	log := observe(t, store, nil, closing())
	for _, want := range []string{"level=ERROR", "gesture=close_thread", "thread_id=9", "no room left"} {
		if !strings.Contains(log, want) {
			t.Errorf("log %q misses %q", log, want)
		}
	}
}

func TestAThreadOfThePlanIsJudgedAsPlanned(t *testing.T) {
	store := observationsOfOneCrew()
	observe(t, store, standingThread(), closing())
	if len(store.recorded) != 1 || store.recorded[0].Verdict != domain.StructureVerdictNo {
		t.Errorf("closing a standing thread gives %+v, want a no", store.recorded)
	}
}

func TestAThreadThatWaitsForAnAnswerClosesOnceItIsGiven(t *testing.T) {
	reader := domain.CrewMember{Party: domain.PlanPartySeat, Seat: "reader", Account: 7, Lineage: 5}
	answer := domain.CrewAnswer{Asked: reader, By: reader}
	automatic := answer
	automatic.IsAutomatic = true
	for name, tried := range map[string]struct {
		answers             []domain.CrewAnswer
		failure             error
		isRefused, isUnread bool
	}{
		"no answer":           {isRefused: true},
		"an automatic answer": {answers: []domain.CrewAnswer{automatic}, isRefused: true},
		"the awaited answer":  {answers: []domain.CrewAnswer{automatic, answer}},
		"unreadable answers":  {failure: errors.New("connection lost"), isUnread: true},
	} {
		threads := fakeCrewThreads{answers: tried.answers, unanswered: tried.failure, origin: domain.CrewThreadOrigin{
			ThreadID: 9, CrewID: 40, Kind: domain.StructureObjectTemplate, Key: "review", OpenedBy: "desk",
			End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsAfterAnswer, Seats: []domain.SeatKey{"reader"}},
		}}
		_, err := judge(blockingCrew(), threads, closing())
		var refusal *domain.Refusal
		isRefused := errors.As(err, &refusal) && refusal.Code == apiv3.CodeStructureRefuses
		if isRefused != tried.isRefused || errors.Is(err, domain.ErrUnavailable) != tried.isUnread || (err != nil) != (tried.isRefused || tried.isUnread) {
			t.Errorf("%s: closing gives %v", name, err)
		}
	}
}

func TestAStoppedGestureLeavesItsAnswer(t *testing.T) {
	store := blockingCrew()
	_, err := judge(store, standingThread(), closing())
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeStructureRefuses {
		t.Fatalf("closing a standing thread gives %v, want a refusal of the structure", err)
	}
	if len(store.recorded) != 1 || store.recorded[0].Verdict != domain.StructureVerdictNo || !store.recorded[0].At.Equal(observedAt) {
		t.Errorf("the refusal leaves %+v", store.recorded)
	}
}

func TestALostAnswerDoesNotChangeTheRefusal(t *testing.T) {
	store := blockingCrew()
	store.failure = errors.New("no room left")
	log, err := judge(store, standingThread(), closing())
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeStructureRefuses || !strings.Contains(log, "no room left") {
		t.Errorf("refused with %v, log %q", err, log)
	}
}

func TestAnUnreadableRuleStopsOnlyWhatACrewInBlockMayForbid(t *testing.T) {
	byOwner := domain.AskedGesture{Kind: domain.StructureGestureCloseThread, Thread: 9, Person: 7}
	byAnotherPerson := domain.AskedGesture{Kind: domain.StructureGestureCloseThread, Thread: 9, Person: 8}
	answering, alerting := closing(), closing()
	answering.Kind, alerting.Kind = domain.StructureGestureReply, domain.StructureGestureAlertAbove
	lost := errors.New("connection lost")
	for _, tc := range []struct {
		name    string
		store   *fakeObservations
		unread  error
		asked   domain.AskedGesture
		stopped bool
	}{
		{"nobody knows yet whether there is a crew", blockingCrew(), lost, closing(), false},
		{"the crew only observes", observationsOfOneCrew(), nil, closing(), false},
		{"the owner", blockingCrew(), nil, byOwner, false},
		{"a reply", blockingCrew(), nil, answering, false},
		{"an alert upwards", blockingCrew(), nil, alerting, false},
		{"another person", blockingCrew(), nil, byAnotherPerson, true},
		{"an agent of a crew in block", blockingCrew(), nil, closing(), true},
	} {
		tc.store.unread, tc.store.planless = tc.unread, lost
		log, err := judge(tc.store, nil, tc.asked)
		if errors.Is(err, domain.ErrUnavailable) != tc.stopped || (err != nil) != tc.stopped {
			t.Errorf("%s: stopped with %v, want stopped %v", tc.name, err, tc.stopped)
		}
		if !strings.Contains(log, "connection lost") {
			t.Errorf("%s: log %q misses the cause", tc.name, log)
		}
	}
}

type askedDesk struct{ needed []domain.NeededAgreement }

func (desk *askedDesk) AskAgreement(_ context.Context, needed domain.NeededAgreement, _ domain.KeptGesture) error {
	desk.needed = append(desk.needed, needed)
	return domain.Conflict(apiv3.CodeStructureAgreement, needed.Why, "Wait.")
}

func twoCrews(other domain.CrewMode) *fakeObservations {
	store := blockingCrew()
	stranger := seatedActor()
	stranger.Asked, stranger.Session, stranger.Lineage = domain.RecordedActor{Agent: 1, Session: 5}, 5, 6
	stranger.Hold = domain.SeatHold{CrewID: 41, Seat: "desk"}
	store.around.Asked = append(store.around.Asked, stranger)
	work := store.works[40]
	work.CrewID, work.Mode = 41, other
	store.works[41] = work
	return store
}

func TestAGestureOfTwoCrewsReadsBothBeforeItAsks(t *testing.T) {
	waking := closing()
	waking.Kind, waking.Targets = domain.StructureGestureWake, []domain.RecordedActor{{Agent: 1, Session: 5}}
	byOwnerOf := func(crewIDs ...int64) []domain.GivenAgreement {
		var given []domain.GivenAgreement
		for _, crewID := range crewIDs {
			given = append(given, domain.GivenAgreement{CrewID: crewID, By: domain.CrewMember{Party: domain.PlanPartyOwner}})
		}
		return given
	}
	paused := twoCrews(domain.CrewBlocks)
	work := paused.works[41]
	work.Situation.Absences = []domain.CrewAbsence{{Seat: "desk"}}
	paused.works[41] = work
	for _, tc := range []struct {
		name  string
		store *fakeObservations
		given []domain.GivenAgreement
		asks  int64
		stops bool
	}{
		{name: "neither foresees it", store: twoCrews(domain.CrewBlocks), asks: 40, stops: true},
		{name: "the first agreed", store: twoCrews(domain.CrewBlocks), given: byOwnerOf(40), asks: 41, stops: true},
		{name: "the second agreed", store: twoCrews(domain.CrewBlocks), given: byOwnerOf(41), asks: 40, stops: true},
		{name: "both agreed", store: twoCrews(domain.CrewBlocks), given: byOwnerOf(40, 41)},
		{name: "the other one only observes", store: twoCrews(domain.CrewObserves), given: byOwnerOf(40)},
		{name: "the other one says no", store: paused, stops: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			desk := &askedDesk{}
			service := NewGestureObserver(directTx{}, tc.store, fixedClock{}, slog.New(slog.DiscardHandler))
			service.SetAgreementDesk(desk)
			input, err := json.Marshal(waking)
			if err != nil {
				t.Fatal(err)
			}
			kept := domain.KeptGesture{Asker: domain.Actor{SessionID: 2}, Call: domain.KeptCallSendSignal, Input: input, Given: tc.given}
			_, err = RepeatGesture(context.Background(), service, kept, func(ctx context.Context, _ domain.Actor, asked domain.AskedGesture) (bool, error) {
				return true, service.ObserveGesture(ctx, asked)
			})
			var asked int64
			if len(desk.needed) > 0 {
				asked = desk.needed[0].CrewID
			}
			if (err != nil) != tc.stops || asked != tc.asks || len(desk.needed) > 1 {
				t.Errorf("err = %v, asked %+v, want crew %d asked and stopped %v", err, desk.needed, tc.asks, tc.stops)
			}
		})
	}
}

func TestAnUnreadPlanLeavesNoLevelsOnlyForACrewThatObserves(t *testing.T) {
	for name, tc := range map[string]struct {
		store *fakeObservations
		stops bool
	}{
		"block":   {store: blockingCrew(), stops: true},
		"observe": {store: observationsOfOneCrew()},
	} {
		tc.store.planless = errors.New("the plan is unread")
		service := NewGestureObserver(directTx{}, tc.store, fixedClock{}, slog.New(slog.DiscardHandler))
		levels, err := service.ReadLevelBounds(context.Background(), domain.AskSeatLevels(domain.RecordedActor{Agent: 1, Session: 2}))
		if (err != nil) != tc.stops || levels.IsBounded() {
			t.Errorf("%s: levels %+v, %v", name, levels, err)
		}
	}
}

func TestDeferredObservationNeverAsksPrematureAgreement(t *testing.T) {
	store := blockingCrew()
	store.works[40] = domain.CrewWork{
		CrewID: 40, StructureID: 4, Version: 2, Mode: domain.CrewBlocks,
		Situation: domain.CrewSituation{
			Owner: 7,
			Plan: domain.StructurePlan{
				Seats:   []domain.Seat{{Key: "desk"}, {Key: "other"}},
				Threads: []domain.PlanThread{{Key: "daily", Participants: []domain.PlanParticipant{{Party: domain.PlanPartySeat, Seat: "other", Entry: domain.PlanParticipantPresent}}}},
			},
		},
	}
	desk := &askedDesk{}
	service := NewGestureObserver(directTx{}, store, fixedClock{}, slog.New(slog.DiscardHandler))
	service.SetAgreementDesk(desk)
	service.SetCrewThreads(fakeCrewThreads{origin: domain.CrewThreadOrigin{ThreadID: 9, CrewID: 40, Key: "daily", IsKept: true}})

	asked := domain.AskedGesture{
		Kind:   domain.StructureGestureEnterThread,
		Thread: 9,
		By:     domain.RecordedActor{Agent: 1, Session: 2},
	}
	kept := domain.KeptGesture{Asker: domain.Actor{Kind: domain.ActorSession, AgentID: 1, SessionID: 2}, Call: domain.KeptCallSetThreadGoal}
	confirmErr := domain.PreFlightRequired("pending_requests", "confirm", "pass --confirm")

	_, err := MakeGesture(context.Background(), service, kept, asked,
		func(ctx context.Context, _ domain.Actor, asked domain.AskedGesture) (bool, error) {
			if err := service.ObserveGesture(DeferObservation(ctx), asked); err != nil {
				return false, err
			}
			return false, confirmErr
		})
	if !errors.Is(err, confirmErr) {
		t.Fatalf("expected 409 --confirm before agreement, got %v", err)
	}
	if len(desk.needed) != 0 {
		t.Fatalf("expected 0 premature agreements under DeferObservation, got %d", len(desk.needed))
	}
}
