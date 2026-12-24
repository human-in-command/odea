package session

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

// candidateSessionsUnreadStub answers one open session and no idle agent.
type candidateSessionsUnreadStub struct {
	sessionports.SessionCandidatesRepository
}

func (r *candidateSessionsUnreadStub) ListCandidateOpenSessions(context.Context, int64, int64) ([]sessionports.CandidateOpenSessionRow, error) {
	return []sessionports.CandidateOpenSessionRow{{ID: 11, Code: "cand1", AgentName: "a", MachineName: "m", AgentType: "claude"}}, nil
}
func (r *candidateSessionsUnreadStub) ListCandidateIdleAgents(context.Context, int64, int64) ([]sessionports.CandidateIdleAgentRow, error) {
	return nil, nil
}

// pulseEndedRepo answers one ended pair on top of the pulse test repository.
type pulseEndedRepo struct {
	pulseTestSessionRepo
}

func (r *pulseEndedRepo) ListPulseEndedSessionPairs(context.Context, []int64, bool, int64) ([]sessionports.PulseAgentSessionPair, error) {
	return []sessionports.PulseAgentSessionPair{{AgentID: 5, SessionID: 11}}, nil
}

// activityRepo answers the reads of the activity views with one owned session.
type activityRepo struct {
	sessionports.SessionActivityRepository
	// minute is the one minute of activity the history holds, on the clock of the test.
	minute time.Time
}

func (r *activityRepo) ListVisibleActivitySessions(context.Context, bool, int64, string) ([]sessionports.ActivitySessionRow, error) {
	return []sessionports.ActivitySessionRow{{MachineName: "m", OwnerUserID: 7, SessionID: 11, Code: "s1", AgentName: "a", AgentType: "claude"}}, nil
}
func (r *activityRepo) ListSessionLastMessages(context.Context, []int64, bool, int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *activityRepo) SumSessionActivityMinutesSince(context.Context, []int64, time.Time) (map[int64]sessionports.ActivityHourSummary, error) {
	return nil, nil
}
func (r *activityRepo) ListActivityHistoryMinutes(context.Context, time.Time, time.Time, int64, string) ([]sessionports.ActivityMinuteRow, error) {
	return []sessionports.ActivityMinuteRow{{SessionID: 11, Minute: r.minute}}, nil
}

// failingSpaces marks every session unreadable and names the failed read.
func failingSpaces(context.Context, int64, []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
	return map[int64]domain.SpaceSet{11: {Unreadable: true}}, []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex}
}

func operatorRequest(method, target string) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	return r.WithContext(context.WithValue(r.Context(), httpx.ActorContextKey{}, domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
}

func wantProjectIndex(t *testing.T, parts []apiv3.UnreadPart) {
	t.Helper()
	if len(parts) != 1 || parts[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", parts)
	}
}

// The activity, its history, the candidates and the pulse put the project index down
// and read `unread` in the JSON they render: the answer names the part instead of
// passing the hidden rows off as absent.
func TestSessionResponsesNameAnUnreadProjectIndex(t *testing.T) {
	clk := ports.NewFakeClock(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	activity := sessionapp.NewService(nil, sessionapp.Stores{Activity: &activityRepo{minute: clk.Now().Add(-time.Minute)}}, nil, clk, "test")

	t.Run("activity", func(t *testing.T) {
		h := NewHandler(Deps{Clock: clk, DBReady: true, Sessions: activity, LoadSessionSpaces: failingSpaces, Reads: &httpx.ReadModel{Clock: clk}})
		rec := httptest.NewRecorder()
		h.handleActivityParity(rec, operatorRequest(http.MethodGet, "/api/v3/activity?context=work"))
		var payload struct {
			Machines []activityMachineJSON `json:"machines"`
			Unread   []apiv3.UnreadPart    `json:"unread"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
		if len(payload.Machines) != 0 {
			t.Fatalf("an unreadable session stays in the activity: %+v", payload.Machines)
		}
		wantProjectIndex(t, payload.Unread)
	})

	t.Run("activity history", func(t *testing.T) {
		h := NewHandler(Deps{Clock: clk, DBReady: true, Sessions: activity, LoadSessionSpaces: failingSpaces, Reads: &httpx.ReadModel{Clock: clk}})
		rec := httptest.NewRecorder()
		h.handleActivityHistoryParity(rec, operatorRequest(http.MethodGet, "/api/v3/activity/history?context=work"))
		var payload struct {
			Sessions []activityHistorySessionJSON `json:"sessions"`
			Unread   []apiv3.UnreadPart           `json:"unread"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
		if len(payload.Sessions) != 0 {
			t.Fatalf("an unreadable session stays in the history: %+v", payload.Sessions)
		}
		wantProjectIndex(t, payload.Unread)
	})

	t.Run("candidates", func(t *testing.T) {
		svc := sessionapp.NewService(nil, sessionapp.Stores{
			Candidates: &candidateSessionsUnreadStub{},
		}, nil, clk, "test")
		h := NewHandler(Deps{Clock: clk, Sessions: svc, LoadSessionSpaces: failingSpaces, Reads: &httpx.ReadModel{Clock: clk}})
		rec := httptest.NewRecorder()
		h.handleUICandidatesParity(rec, operatorRequest(http.MethodGet, "/api/v3/ui/candidates?context=work"))
		var payload struct {
			Sessions []candidateSessionItem `json:"sessions"`
			Unread   []apiv3.UnreadPart     `json:"unread"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode %s: %v", rec.Body.String(), err)
		}
		if len(payload.Sessions) != 0 {
			t.Fatalf("an unreadable candidate session stays: %+v", payload.Sessions)
		}
		wantProjectIndex(t, payload.Unread)
	})

	t.Run("pulse ended sessions", func(t *testing.T) {
		repo := &pulseEndedRepo{pulseTestSessionRepo{agents: []sessionports.PulseAgentRow{{ID: 5, Name: "a", Machine: "m", OwnerUserID: 7}}}}
		h := NewHandler(Deps{
			Clock:                       clk,
			Reads:                       &httpx.ReadModel{Clock: clk},
			Sessions:                    sessionapp.NewService(nil, sessionapp.Stores{Pulse: repo, Support: repo}, nil, clk, "test"),
			LoadSessionSpaces:           failingSpaces,
			PulseForeignSessionsVisible: allForeignSessionsVisible,
		})
		_, body, raw := callPulseHandler(t, h, domain.Actor{Kind: domain.ActorOperator, UserID: 7}, "/api/v3/pulse?context=work")
		if len(body.Unread) != 1 || body.Unread[0] != apiv3.UnreadPartProjectIndex {
			t.Fatalf("unread = %v, want [project_index] (raw=%s)", body.Unread, raw)
		}
	})
}
