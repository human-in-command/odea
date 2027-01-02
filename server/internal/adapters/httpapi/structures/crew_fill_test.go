package structures

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type fillRouteStore struct {
	pauseRouteStore
	nextActionID int64
	machines     []domain.ReinforcementMachine
}

func (store *fillRouteStore) GetCrewAtWork(_ context.Context, _, crewID int64) (domain.CrewAtWork, error) {
	for _, crew := range store.crews {
		if crew.ID == crewID {
			return crew, nil
		}
	}
	return domain.CrewAtWork{}, domain.ErrNotFound
}

func (store *fillRouteStore) ReadCrewWork(_ context.Context, crewID int64, _ domain.AskedGesture) (domain.CrewWork, bool, error) {
	for _, crew := range store.crews {
		if crew.ID != crewID {
			continue
		}
		var sessions []domain.CrewSession
		for seatKey, count := range crew.Held {
			for idx := 0; idx < count; idx++ {
				sessions = append(sessions, domain.CrewSession{Seat: seatKey})
			}
		}
		return domain.CrewWork{
			CrewID:      crew.ID,
			StructureID: crew.StructureID,
			Version:     crew.Version,
			Mode:        crew.Mode,
			Situation: domain.CrewSituation{
				CrewID:         crew.ID,
				Owner:          1,
				Plan:           store.version.Plan,
				Sessions:       sessions,
				Absences:       crew.Absences,
				PausedManually: crew.PausedAt != nil,
			},
		}, true, nil
	}
	return domain.CrewWork{}, false, nil
}

func (store *fillRouteStore) ReadReinforcementSources(context.Context, int64, int64, domain.SeatKey) (string, []domain.ReinforcementHolder, []domain.ReinforcementMachine, error) {
	return "shop-repo", nil, store.machines, nil
}

func (store *fillRouteStore) LaunchSeatReinforcement(_ context.Context, req domain.ReinforcementLaunchRequest) (int64, error) {
	store.nextActionID++
	for index := range store.crews {
		if store.crews[index].ID == req.CrewID {
			if store.crews[index].Held == nil {
				store.crews[index].Held = map[domain.SeatKey]int{}
			}
			store.crews[index].Held[req.Seat]++
		}
	}
	return store.nextActionID, nil
}

func TestCrewFillHTTPRoute(t *testing.T) {
	now := fixedClock{}.Now()
	plan := domain.StructurePlan{
		Seats: []domain.Seat{
			{Key: "lead", Name: "Lead", HeldBy: domain.PlanCount{AtMost: 1}, Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert}, AnswerWithin: domain.PlanDuration(2 * time.Hour)},
			{Key: "desk", Name: "Desk", Above: "lead", HeldBy: domain.PlanCount{AtMost: 1}, Levels: domain.SeatLevels{Lowest: domain.CognitiveLevelMax, Highest: domain.CognitiveLevelMax}, AnswerWithin: domain.PlanDuration(2 * time.Hour)},
		},
	}
	store := &fillRouteStore{
		pauseRouteStore: pauseRouteStore{
			oneStructure: oneStructure{
				record:  domain.StructureRecord{ID: 5, OwnerUserID: 1, Name: "Support", LastVersion: 1, LastValidated: 1},
				version: domain.StructureVersion{StructureID: 5, Number: 1, Name: "Support", Plan: plan, ValidatedAt: &now},
				crews:   []domain.CrewAtWork{{Crew: domain.Crew{ID: 8, StructureID: 5, Version: 1, Name: "Team", Mode: domain.CrewObserves}, Held: map[domain.SeatKey]int{}}},
			},
		},
		machines: []domain.ReinforcementMachine{{MachineID: 1, MachineName: "nomade", ConnectorSeenAt: &now, DeclaredRepos: []string{"shop-repo"}}},
	}
	svc := structuresapp.NewService(directTx{}, structuresapp.Stores{
		Structures: store, Versions: store, Documents: store, Crews: store, Locks: store, Seats: store, Loads: store,
		Changes: store, Callers: store, Owners: store, Threads: store, ThreadEntries: store,
		CrewDocuments: store, Waiting: store, Places: store, Work: store, ThreadChanges: store,
		Occupants: store, Releases: store,
		Agreements: noAgreements{}, Attention: store, Works: store, Readable: store,
	}, nil, fixedClock{})
	svc.SetCrewFiller(store, store)

	mux := http.NewServeMux()
	Register(mux, svc, nil, nil)

	doReq := func(actor domain.Actor, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	agent := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 9}

	readBefore := doReq(owner, http.MethodGet, "/api/v3/ui/structures/5")
	if readBefore.Code != http.StatusOK || strings.Contains(readBefore.Body.String(), `"fill"`) {
		t.Fatalf("GET structure should omit fill: %d %s", readBefore.Code, readBefore.Body.String())
	}

	filled := doReq(owner, http.MethodPost, "/api/v3/ui/crews/8/fill")
	if filled.Code != http.StatusOK {
		t.Fatalf("POST fill status = %d, body = %s", filled.Code, filled.Body.String())
	}
	var payload structureJSON
	if err := json.Unmarshal(filled.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode fill response: %v", err)
	}
	if payload.Fill == nil || payload.Fill.CrewID != 8 || len(payload.Fill.Seats) != 2 {
		t.Fatalf("payload.Fill = %+v", payload.Fill)
	}
	if payload.Fill.Seats[0].Status != domain.CrewFillLaunched || payload.Fill.Seats[1].Reason != domain.CrewFillLevelMax {
		t.Fatalf("fill seats = %+v", payload.Fill.Seats)
	}
	if len(payload.Crews) != 1 || payload.Crews[0].EmptySeats != 1 {
		t.Fatalf("crews empty_seats = %+v, want 1", payload.Crews)
	}

	store.crews[0].PausedAt = &now
	paused := doReq(owner, http.MethodPost, "/api/v3/ui/crews/8/fill")
	if paused.Code != http.StatusConflict || !strings.Contains(paused.Body.String(), string(apiv3.CodeStructureRefuses)) {
		t.Fatalf("paused fill = %d %s, want 409 structure_refuses", paused.Code, paused.Body.String())
	}

	missing := doReq(owner, http.MethodPost, "/api/v3/ui/crews/999/fill")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("unknown crew fill = %d, want 404", missing.Code)
	}

	forbidden := doReq(agent, http.MethodPost, "/api/v3/ui/crews/8/fill")
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("agent calling UI fill = %d, want 403", forbidden.Code)
	}

	noPublic := doReq(agent, http.MethodPost, "/api/v3/crews/8/fill")
	if noPublic.Code != http.StatusNotFound {
		t.Fatalf("public agent fill route must not exist in 1.5: status=%d", noPublic.Code)
	}
}
