package structures

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

type waitingCrew struct {
	structuresports.WaitingChangeRepository
	structuresports.SeatPlaceRepository
	structuresports.SeatWorkRepository
	structuresports.StandingThreadChangeRepository
	waiting *domain.WaitingCrewChange
	open    []domain.SeatWorkRequest
	settled domain.CrewChangeState
	ofCrew  int64
	ofSeat  domain.SeatKey
	facts   domain.CrewRemovalFacts
}

func (store *waitingCrew) KeepDetachedReaders(context.Context, int64, int64, []domain.SeatKey) error {
	return nil
}

func (crew *waitingCrew) GetWaitingChange(context.Context, int64) (*domain.WaitingCrewChange, error) {
	return crew.waiting, nil
}

func (crew *waitingCrew) SettleCrewChange(_ context.Context, _, _ int64, state domain.CrewChangeState, _ time.Time) error {
	crew.settled, crew.waiting = state, nil
	return nil
}

func (crew *waitingCrew) CancelWaitingRemoval(_ context.Context, _, _ int64, _ time.Time) error {
	crew.settled, crew.waiting = domain.CrewChangeReplaced, nil
	return nil
}

func (crew *waitingCrew) StopCrewLaunchedHolds(context.Context, int64, time.Time) (map[domain.SeatKey][]int64, error) {
	return map[domain.SeatKey][]int64{}, nil
}

func (crew *waitingCrew) ReadCrewRemovalFacts(context.Context, int64, int64, int64, time.Time) (domain.CrewRemovalFacts, error) {
	return crew.facts, nil
}

func (crew *waitingCrew) SaveReadiness(_ context.Context, _, _ int64, asked []domain.SeatReadiness) error {
	crew.waiting.Asked = asked
	return nil
}

func (crew *waitingCrew) ListSeatPlaces(context.Context, int64) ([]domain.SeatPlace, error) {
	return []domain.SeatPlace{{HoldID: 1, Seat: "desk", SessionID: 9, IsAwake: true}, {HoldID: 2, Seat: "desk", SessionID: 10, IsAwake: true}}, nil
}

func (crew *waitingCrew) ListOpenRequests(context.Context, []int64, []int64) ([]domain.SeatWorkRequest, error) {
	return crew.open, nil
}

func (crew *waitingCrew) ListOpenedThreads(context.Context, int64, domain.SeatKey) ([]domain.SeatWorkThread, error) {
	return nil, nil
}

func (store *oneStructure) LockCrew(context.Context, int64, int64) (domain.CrewAtWork, error) {
	return store.crews[0], nil
}

func (store *oneStructure) GetCrewAtWork(context.Context, int64, int64) (domain.CrewAtWork, error) {
	return store.crews[0], nil
}

func (store *oneStructure) GetCrew(context.Context, int64, int64) (domain.Crew, error) {
	return store.crews[0].Crew, nil
}

func (store *oneStructure) UpdateCrew(_ context.Context, crew domain.Crew) error {
	store.crews = nil
	if crew.RemovedAt == nil {
		store.crews = []domain.CrewAtWork{{Crew: crew}}
	}
	return nil
}

func (store *oneStructure) ListSeatHolders(context.Context, int64) (map[domain.SeatKey][]string, error) {
	return map[domain.SeatKey][]string{}, nil
}

func (store *oneStructure) EndOtherSeatHolds(context.Context, int64, []domain.SeatKey, time.Time) (map[domain.SeatKey][]int64, error) {
	return map[domain.SeatKey][]int64{}, nil
}

func (store *oneStructure) GetSessionSeat(context.Context, int64, int64) (domain.SeatKey, int64, error) {
	return store.ofSeat, store.ofCrew, nil
}

func benchWithARemovalThatWaits() *oneStructure {
	return &oneStructure{
		record: domain.StructureRecord{ID: 5, OwnerUserID: 1, LastVersion: 1, LastOpen: 1},
		version: domain.StructureVersion{StructureID: 5, Number: 1, Name: "Support", Plan: domain.StructurePlan{Seats: []domain.Seat{{
			Key: "desk", Name: "Front desk", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert}, HeldBy: domain.PlanCount{Unlimited: true},
			SessionsEnd: domain.SeatSessionEndsWhenStopped,
		}}}},
		crews: []domain.CrewAtWork{{Crew: domain.Crew{ID: 8, StructureID: 5, Version: 1, Name: "Shop", Mode: domain.CrewObserves}}},
		waitingCrew: waitingCrew{ofCrew: 8, ofSeat: "desk", waiting: &domain.WaitingCrewChange{
			ChangeID: 3, CrewID: 8, OwnerUserID: 1, StructureID: 5, Version: 1, Gesture: domain.CrewChangeRemove, Since: written,
		}},
	}
}

func TestACrewShowsWhatItWaitsFor(t *testing.T) {
	store := benchWithARemovalThatWaits()
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	const want = `"waiting_change":{"change_id":3,"gesture":"remove","structure_id":5,"version":1,"since":"2027-01-04T09:00:00Z",` +
		`"seats":[{"seat":"desk","name":"Front desk","sessions":"every","ready":0,"expected":2}]}`
	if read := call(store, owner, http.MethodGet, "/structures/5", ""); read.Code != http.StatusOK || !strings.Contains(read.Body.String(), want) {
		t.Errorf("read = %d %s", read.Code, read.Body)
	}
	if applied := call(store, owner, http.MethodPost, "/crews/8/apply", ""); applied.Code != http.StatusOK || store.settled != domain.CrewChangeApplied || strings.Contains(applied.Body.String(), "waiting_change") {
		t.Errorf("applied = %d %s", applied.Code, applied.Body)
	}
	store = benchWithARemovalThatWaits()
	store.waiting = nil
	if none := call(store, owner, http.MethodPost, "/crews/8/apply", ""); none.Code != http.StatusConflict || !strings.Contains(none.Body.String(), "No change waits in this crew.") {
		t.Errorf("nothing waits = %d %s", none.Code, none.Body)
	}
}

func TestAnAgentSaysThatItsSeatIsReady(t *testing.T) {
	store := benchWithARemovalThatWaits()
	ready := callAsAgent(store, http.MethodPost, "/crews/8/ready", `{}`)
	if got := ready.Body.String(); ready.Code != http.StatusOK || !strings.Contains(got, `"ready":1,"expected":2`) || !strings.Contains(got, "Noted: the seat is ready.") ||
		!strings.Contains(got, "its removal, until the seats are ready (desk 1 of 2)") {
		t.Errorf("ready = %d %s", ready.Code, got)
	}
	if again := callAsAgent(store, http.MethodPost, "/crews/8/ready", `{"seat":"desk"}`); again.Code != http.StatusConflict {
		t.Errorf("again = %d %s", again.Code, again.Body)
	}
	if bad := callAsAgent(store, http.MethodPost, "/crews/none/ready", `{}`); bad.Code != http.StatusUnprocessableEntity {
		t.Errorf("a name = %d %s", bad.Code, bad.Body)
	}
}
