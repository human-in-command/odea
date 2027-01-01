package gestures

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	structuresports "odea/server/internal/ports/structures"
)

var observedAt = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

type fixedClock struct{ ports.Clock }

func (fixedClock) Now() time.Time { return observedAt }

type countedTx struct {
	ports.TxManager
	opened int
}

func (tx *countedTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	tx.opened++
	return fn(ctx)
}

type fakeObservations struct {
	around   domain.GestureSurroundings
	works    map[int64]domain.CrewWork
	failure  error
	recorded []domain.StructureObservation
}

func (store *fakeObservations) ReadGestureSurroundings(context.Context, domain.AskedGesture) (domain.GestureSurroundings, error) {
	return store.around, nil
}

func (store *fakeObservations) ReadCrewWork(_ context.Context, crewID int64, _ domain.AskedGesture) (domain.CrewWork, bool, error) {
	work, isWorking := store.works[crewID]
	return work, isWorking, nil
}

func (store *fakeObservations) RecordObservations(_ context.Context, observations []domain.StructureObservation) error {
	store.recorded = append(store.recorded, observations...)
	return store.failure
}

type fakeCrewThreads struct {
	structuresports.CrewThreadRepository
	origin domain.CrewThreadOrigin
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

func observe(store *fakeObservations, threads structuresports.CrewThreadRepository, asked domain.AskedGesture) (*countedTx, string) {
	var log bytes.Buffer
	tx := &countedTx{}
	service := NewService(tx, store, fixedClock{}, slog.New(slog.NewTextHandler(&log, nil)))
	if threads != nil {
		service.SetCrewThreads(threads)
	}
	service.ObserveGesture(context.Background(), asked)
	return tx, log.String()
}

func TestAGestureOfACrewIsRecordedWithItsAuthor(t *testing.T) {
	store := observationsOfOneCrew()
	tx, log := observe(store, nil, closing())
	if len(store.recorded) != 1 || tx.opened != 1 || log != "" {
		t.Fatalf("recorded %+v in %d transactions, log %q", store.recorded, tx.opened, log)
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
	if observe(store, nil, closing()); len(store.recorded) != 0 {
		t.Errorf("recorded %+v without a crew", store.recorded)
	}
	removed := observationsOfOneCrew()
	removed.works = nil
	if observe(removed, nil, closing()); len(removed.recorded) != 0 {
		t.Errorf("recorded %+v for a removed crew", removed.recorded)
	}
}

func TestAFailedObservationIsLoggedAndStopsNothing(t *testing.T) {
	store := observationsOfOneCrew()
	store.failure = errors.New("no room left")
	_, log := observe(store, nil, closing())
	for _, want := range []string{"level=ERROR", "gesture=close_thread", "thread_id=9", "no room left"} {
		if !strings.Contains(log, want) {
			t.Errorf("log %q misses %q", log, want)
		}
	}
}

func TestAThreadOfThePlanIsJudgedAsPlanned(t *testing.T) {
	store := observationsOfOneCrew()
	threads := fakeCrewThreads{origin: domain.CrewThreadOrigin{
		ThreadID: 9, CrewID: 40, Kind: domain.StructureObjectThread, Key: "daily", End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever},
	}}
	observe(store, threads, closing())
	if len(store.recorded) != 1 || store.recorded[0].Verdict != domain.StructureVerdictNo {
		t.Errorf("closing a standing thread gives %+v, want a no", store.recorded)
	}
}
