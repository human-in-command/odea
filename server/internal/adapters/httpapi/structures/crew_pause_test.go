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
)

type pauseRouteStore struct {
	oneStructure
	pausedAt     *time.Time
	pausedBySeat domain.SeatKey
}

func (s *pauseRouteStore) GetCrew(_ context.Context, _, crewID int64) (domain.Crew, error) {
	for _, c := range s.crews {
		if c.ID == crewID {
			return c.Crew, nil
		}
	}
	return domain.Crew{}, domain.ErrNotFound
}

func (s *pauseRouteStore) LockCrew(_ context.Context, _, crewID int64) (domain.CrewAtWork, error) {
	for _, c := range s.crews {
		if c.ID == crewID {
			return c, nil
		}
	}
	return domain.CrewAtWork{}, domain.ErrNotFound
}

func (s *pauseRouteStore) ListSeatLoads(context.Context, int64, []domain.SeatKey) (map[domain.SeatKey][]domain.SeatHolderLoad, error) {
	return nil, nil
}

func (s *pauseRouteStore) SetCrewManualPause(_ context.Context, crewID int64, pausedAt *time.Time, bySeat domain.SeatKey) error {
	s.pausedAt, s.pausedBySeat = pausedAt, bySeat
	for i := range s.crews {
		if s.crews[i].ID == crewID {
			s.crews[i].PausedAt = pausedAt
			s.crews[i].PausedBySeat = bySeat
		}
	}
	return nil
}

func (s *pauseRouteStore) ClearCrewPause(_ context.Context, crewID int64) error {
	s.pausedAt, s.pausedBySeat = nil, ""
	for i := range s.crews {
		if s.crews[i].ID == crewID {
			s.crews[i].PausedAt = nil
			s.crews[i].PausedBySeat = ""
			s.crews[i].Absences = nil
		}
	}
	return nil
}

func (s *pauseRouteStore) LiftCrewAbsences(_ context.Context, crewID int64, now time.Time) (bool, error) {
	for i := range s.crews {
		if s.crews[i].ID == crewID {
			for j := range s.crews[i].Absences {
				s.crews[i].Absences[j].PauseLifted = true
				t := now
				s.crews[i].Absences[j].LiftedAt = &t
			}
		}
	}
	return true, nil
}

func (s *pauseRouteStore) ApplyCrewAbsenceDiff(context.Context, int64, domain.CrewPauseDiff) ([]domain.SeatKey, bool, error) {
	return nil, false, nil
}

func (s *pauseRouteStore) PostCrewPauseAlert(context.Context, int64, int64, []domain.SeatKey, time.Time) (int64, error) {
	return 0, nil
}

func (s *pauseRouteStore) ResumeCrewOverdueWakeups(context.Context, int64, time.Time, *time.Location) ([]domain.MissedWakeupNotice, error) {
	return nil, nil
}

func TestCrewPauseAndResumeHTTPRoutes(t *testing.T) {
	plan := domain.StructurePlan{
		Seats: []domain.Seat{
			{Key: "lead", Name: "Lead", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert}, AnswerWithin: domain.PlanDuration(2 * time.Hour)},
			{Key: "desk", Name: "Desk", Above: "lead", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert}, AnswerWithin: domain.PlanDuration(2 * time.Hour)},
		},
	}
	store := &pauseRouteStore{
		oneStructure: oneStructure{
			record:  domain.StructureRecord{ID: 5, OwnerUserID: 1, Name: "Support", LastVersion: 1, LastValidated: 1},
			version: domain.StructureVersion{StructureID: 5, Number: 1, Name: "Support", Plan: plan},
			crews:   []domain.CrewAtWork{{Crew: domain.Crew{ID: 8, StructureID: 5, Version: 1, Name: "Team", Mode: domain.CrewBlocks}, Held: map[domain.SeatKey]int{"lead": 1}}},
		},
	}
	store.ofCrew, store.ofSeat = 8, "lead"
	svc := structuresapp.NewService(directTx{}, structuresapp.Stores{
		Structures: store, Versions: store, Documents: store, Crews: store, Locks: store, Seats: store, Loads: store,
		Changes: store, Callers: store, Owners: store, Threads: store, ThreadEntries: store,
		CrewDocuments: store, Waiting: store, Places: store, Work: store, ThreadChanges: store,
		Occupants: store, Releases: store,
		Agreements: noAgreements{}, Attention: store, Works: store, Readable: store,
	}, nil, fixedClock{})
	svc.SetCrewPauses(store, time.UTC)

	mux := http.NewServeMux()
	Register(mux, svc, nil, nil)

	ownerReq := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{Kind: domain.ActorOperator, UserID: 1}))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	rec := ownerReq(http.MethodPost, "/api/v3/ui/crews/8/pause", "{}")
	if rec.Code != http.StatusOK {
		t.Fatalf("UI pause status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var pausedView structureJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &pausedView); err != nil || len(pausedView.Crews) != 1 || !pausedView.Crews[0].Paused || !pausedView.Crews[0].PausedManually {
		t.Fatalf("UI pause view = %+v, err=%v", pausedView.Crews, err)
	}

	rec = ownerReq(http.MethodPost, "/api/v3/ui/crews/8/resume", `{"lift_absence":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("UI resume status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resumedView structureJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &resumedView); err != nil || len(resumedView.Crews) != 1 || resumedView.Crews[0].Paused {
		t.Fatalf("UI resume view = %+v, err=%v", resumedView.Crews, err)
	}

	agentReq := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 9}))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	rec = agentReq("/api/v3/crews/8/pause", "{}")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"paused":true`) {
		t.Fatalf("agent pause = %d, %s", rec.Code, rec.Body.String())
	}
	rec = agentReq("/api/v3/crews/8/resume", `{"lift_absence":true}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("agent resume lift_absence=true status = %d, want 403", rec.Code)
	}
	rec = agentReq("/api/v3/crews/8/resume", "{}")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"paused":true`) {
		t.Fatalf("agent resume = %d, %s", rec.Code, rec.Body.String())
	}
}
