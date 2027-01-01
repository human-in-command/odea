package structures

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type seatedCrew struct {
	occupants []domain.SeatOccupant
	occupancy domain.SeatOccupancy
	freed     int64
}

func (crew *seatedCrew) ListSeatOccupants(context.Context, []int64) ([]domain.SeatOccupant, error) {
	return crew.occupants, nil
}

func (crew *seatedCrew) LockSeatOccupancy(_ context.Context, _, sessionID int64) (domain.SeatOccupancy, error) {
	if crew.occupancy.SessionID != sessionID {
		return domain.SeatOccupancy{}, domain.ErrNotFound
	}
	return crew.occupancy, nil
}

func (crew *seatedCrew) ListSeatStandingThreads(context.Context, int64, int64) ([]domain.SeatStandingThread, error) {
	return nil, nil
}

func (crew *seatedCrew) ListOpenCrewThreads(context.Context, int64) ([]domain.CrewThreadOrigin, error) {
	return nil, nil
}

func (crew *seatedCrew) PassOnRequests(context.Context, domain.SeatLeave, time.Time) ([]domain.MovedRequest, error) {
	return nil, nil
}

func (crew *seatedCrew) EndSeatHold(_ context.Context, _, holdID int64, _ domain.SeatHoldEnd, _ time.Time) error {
	crew.freed, crew.occupants = holdID, nil
	return nil
}

func (crew *seatedCrew) TellFreedSession(context.Context, int64, string, time.Time) error { return nil }

func seatedStructure() *oneStructure {
	deliverer, ended := "connector", written.Add(-time.Minute)
	beat := written.Add(-10 * time.Second)
	return &oneStructure{
		record:  domain.StructureRecord{ID: 5, OwnerUserID: 1, LastVersion: 1, LastValidated: 1, LastOpen: 1},
		version: domain.StructureVersion{StructureID: 5, Number: 1, ValidatedAt: &written, Plan: domain.StructurePlan{Seats: []domain.Seat{{Key: "desk", Name: "Front desk"}}}},
		crews:   []domain.CrewAtWork{{Crew: domain.Crew{ID: 8, StructureID: 5, Version: 1, Name: "Shop", Mode: domain.CrewObserves}, Held: map[domain.SeatKey]int{"desk": 3}}},
		seatedCrew: seatedCrew{
			occupants: []domain.SeatOccupant{
				{CrewID: 8, Seat: "desk", SessionID: 12, Code: "k3f9a", DisplayName: "Reception", Repo: "shop", Machine: "laptop", Deliverer: &deliverer, HeartbeatAt: &beat, LastSeenAt: beat},
				{CrewID: 8, Seat: "desk", SessionID: 13, Code: "bbbbb", DisplayName: "bbbbb", Repo: "shop", Machine: "laptop", LastSeenAt: ended, EndedAt: &ended, IsAsleep: true},
			},
			occupancy: domain.SeatOccupancy{HoldID: 70, SessionID: 12, Seat: "desk"},
		},
	}
}

func TestTheSheetNamesWhoHoldsEachSeatToTheOwnerOnly(t *testing.T) {
	const want = `"holders":{"desk":3},"seated":{"desk":[` +
		`{"id":12,"code":"k3f9a","display_name":"Reception","repo":"shop","machine":"laptop","state":"listening"},` +
		`{"id":13,"code":"bbbbb","display_name":"bbbbb","repo":"shop","machine":"laptop","state":"hibernated"}]}`
	store := seatedStructure()
	read := call(store, domain.Actor{Kind: domain.ActorOperator, UserID: 1}, http.MethodGet, "/structures/5", "")
	if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), want) {
		t.Errorf("owner: %d %s\nwant %s", read.Code, read.Body, want)
	}
	store.ofCrew, store.ofSeat = 8, "desk"
	agent := callAsAgent(store, http.MethodGet, "/structures/5", "")
	if agent.Code != http.StatusOK || strings.Contains(agent.Body.String(), "seated") || strings.Contains(agent.Body.String(), "Reception") {
		t.Errorf("agent: %d %s", agent.Code, agent.Body)
	}
}

func TestTheOwnerTakesASessionOutOfItsSeat(t *testing.T) {
	store := seatedStructure()
	resp := call(store, domain.Actor{Kind: domain.ActorOperator, UserID: 1}, http.MethodDelete, "/crews/8/seats/desk/sessions/12", "")
	if resp.Code != http.StatusOK || store.freed != 70 || !strings.Contains(resp.Body.String(), `"seated":{}`) {
		t.Errorf("freed hold %d: %d %s", store.freed, resp.Code, resp.Body)
	}
	for path, code := range map[string]int{"desk/sessions/99": http.StatusNotFound, "lead/sessions/12": http.StatusNotFound, "desk/sessions/none": http.StatusUnprocessableEntity} {
		if resp := call(seatedStructure(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, http.MethodDelete, "/crews/8/seats/"+path, ""); resp.Code != code {
			t.Errorf("%s: %d %s, want %d", path, resp.Code, resp.Body, code)
		}
	}
	stopping := seatedStructure()
	stopping.occupancy.IsStopping = true
	if resp := call(stopping, domain.Actor{Kind: domain.ActorOperator, UserID: 1}, http.MethodDelete, "/crews/8/seats/desk/sessions/12", ""); resp.Code != http.StatusConflict || stopping.freed != 0 {
		t.Errorf("a session already stopping: %d %s", resp.Code, resp.Body)
	}
	if resp := call(seatedStructure(), domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 9}, http.MethodDelete, "/crews/8/seats/desk/sessions/12", ""); resp.Code != http.StatusForbidden {
		t.Errorf("an agent: %d %s", resp.Code, resp.Body)
	}
}
