package session

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type pulseWakeupTestRepo struct {
	wakeups          []sessionports.PulseScheduledWakeupRow
	memberThreads    map[int64]bool
	err              error
	queriedThreadIDs []int64
	calls            int
}

func (r *pulseWakeupTestRepo) ListPulseScheduledWakeups(_ context.Context, actor domain.Actor, threadIDs []int64) ([]sessionports.PulseScheduledWakeupRow, error) {
	r.calls++
	r.queriedThreadIDs = append([]int64(nil), threadIDs...)
	if r.err != nil {
		return nil, r.err
	}
	if actor.Kind != domain.ActorSession && actor.Kind != domain.ActorOperator {
		return nil, nil
	}
	allowed := make(map[int64]bool, len(threadIDs))
	for _, id := range threadIDs {
		allowed[id] = true
	}
	var out []sessionports.PulseScheduledWakeupRow
	for _, row := range r.wakeups {
		if !allowed[row.ThreadID] {
			continue
		}
		canRead := actor.Kind == domain.ActorOperator || r.memberThreads[row.ThreadID]
		row.CanReadBody = canRead
		if !canRead {
			row.Body = ""
		}
		out = append(out, row)
	}
	return out, nil
}

func TestPulseScheduledWakeupsScopesMaskingAndPaused(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	fire1 := time.Date(2026, 12, 29, 15, 30, 0, 0, time.UTC)
	fire2 := time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC)
	ends2 := time.Date(2026, 12, 30, 18, 0, 0, 0, time.UTC)
	intervalSec := 3600

	sessRepo := &pulseTestSessionRepo{
		agents: []sessionports.PulseAgentRow{
			{ID: 1, MachineID: 10, OwnerUserID: 7, OwnerName: "Caller", Name: "dev", Machine: "box", AgentType: "claude-code", Handle: "dev@box"},
		},
		openSessions: []sessionports.PulseOpenSessionRow{
			{AgentID: 1, SessionID: 101, Code: "s101", StartedAt: now, LastSeenAt: now, WakeMode: domain.WakeModePush},
		},
	}
	wakeRepo := &pulseWakeupTestRepo{
		memberThreads: map[int64]bool{10: true, 20: true},
		wakeups: []sessionports.PulseScheduledWakeupRow{
			{
				ThreadID: 10, ThreadSubject: "Odea work", Number: 1, Body: "Check\n\nCI   status",
				FirstFireAt: fire1, EndsAt: &fire1, NextFireAt: &fire1,
				SetByAgentID: 1, SetByName: "dev", SetByMachine: "box", SetByType: "claude-code",
				SetByOwnerID: 7, SetByOwner: "Caller", Paused: false,
			},
			{
				ThreadID: 20, ThreadSubject: "Other project", Number: 2, Body: "Nightly check",
				FirstFireAt: fire2, IntervalSec: &intervalSec, EndsAt: &ends2, NextFireAt: &fire2,
				SetByAgentID: 2, SetByName: "secret-agent", SetByMachine: "secret-host", SetByType: "codex",
				SetByOwnerID: 99, SetByOwner: "Alice", Paused: true,
			},
			{
				ThreadID: 30, ThreadSubject: "Unjoined owner thread", Number: 3, Body: "Secret owner body",
				FirstFireAt: fire1, EndsAt: &fire1, NextFireAt: &fire1,
				SetByAgentID: 1, SetByName: "dev", SetByMachine: "box", SetByType: "claude-code",
				SetByOwnerID: 7, SetByOwner: "Caller", Paused: false,
			},
			{
				ThreadID: 40, ThreadSubject: "Private foreign thread", Number: 4, Body: "Never visible",
				FirstFireAt: fire1, EndsAt: &fire1, NextFireAt: &fire1,
				SetByAgentID: 2, SetByName: "secret-agent", SetByMachine: "secret-host", SetByType: "codex",
				SetByOwnerID: 99, SetByOwner: "Alice", Paused: false,
			},
		},
	}

	clk := ports.NewFakeClock(now)
	svc := sessionapp.NewService(nil, sessionapp.Stores{Pulse: sessRepo, PulseWakeups: wakeRepo}, nil, clk, "test")
	repoOdea := int64(1)
	uiRepo := &pulseTestUIRepo{
		index: domain.NewProjectIndex([]domain.ProjectIndexRepo{
			{ID: repoOdea, CanonicalKey: "github.com/org/odea", DisplayName: "Odea"},
			{ID: 2, CanonicalKey: "github.com/org/other", DisplayName: "Other"},
		}, nil, nil, nil),
		rows: []httpx.SessionProjectRow{
			{SessionID: 101, MachineOwner: 7, Input: domain.SessionProjectInput{RepositoryID: &repoOdea}},
		},
	}
	reads := &httpx.ReadModel{
		Clock: clk,
		LoadContexts: func(_ context.Context, _ int64, tids []int64) map[int64]httpx.ThreadContext {
			out := make(map[int64]httpx.ThreadContext, len(tids))
			for _, id := range tids {
				switch id {
				case 10, 30:
					out[id] = httpx.ThreadContext{Projects: []string{"odea"}}
				case 20:
					out[id] = httpx.ThreadContext{Projects: []string{"other"}}
				}
			}
			return out
		},
		PublicAgentNames: &pulseTestPubNames{
			names: map[int64]domain.PublicAgentName{
				2: {Name: "Alice · Codex"},
			},
		},
	}
	handler := NewHandler(Deps{
		Clock:                  clk,
		Location:               time.UTC,
		Logger:                 slog.Default(),
		Sessions:               svc,
		Reads:                  reads,
		LoadProjectIndex:       uiRepo.LoadProjectIndex,
		ListSessionProjectRows: uiRepo.ListSessionProjectRows,
		ListVisibleThreadIDs: func(_ context.Context, actor domain.Actor) ([]int64, error) {
			if actor.UserID == 7 {
				return []int64{10, 20, 30}, nil
			}
			return nil, nil
		},
		AuthorizeThreadRead: func(_ context.Context, _ domain.Actor, tid int64) error {
			if tid == 20 || tid == 30 {
				return nil
			}
			return domain.ErrForbidden
		},
	})

	callPulseAs := func(actor domain.Actor, query string) (apiv3.PulseResponse, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v3/pulse"+query, nil)
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
		rec := httptest.NewRecorder()
		handler.handlePulseParity(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/v3/pulse%s status = %d, body = %s", query, rec.Code, rec.Body.String())
		}
		var resp apiv3.PulseResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode pulse response: %v", err)
		}
		return resp, rec.Body.String()
	}

	sessActor := domain.Actor{Kind: domain.ActorSession, UserID: 7, AgentID: 1, SessionID: 101}
	opActor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	machActor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 10}

	t.Run("default scope lists joined and unjoined owner wakeups, omitting summary on unjoined", func(t *testing.T) {
		resp, raw := callPulseAs(sessActor, "")
		if len(resp.ScheduledWakeups) != 2 {
			t.Fatalf("got %d wakeups, want 2: %+v", len(resp.ScheduledWakeups), resp.ScheduledWakeups)
		}
		first := resp.ScheduledWakeups[0]
		if first.ThreadID != 10 || first.Summary == nil || *first.Summary != "Check CI status" || first.Recurrence != nil || first.Paused {
			t.Fatalf("unexpected first wakeup: %+v", first)
		}
		if first.SetBy == nil || *first.SetBy != "dev@box" {
			t.Fatalf("SetBy = %v, want dev@box", first.SetBy)
		}
		unjoined := resp.ScheduledWakeups[1]
		if unjoined.ThreadID != 30 || unjoined.Summary != nil {
			t.Fatalf("unjoined wakeup = %+v, want thread 30 with nil summary", unjoined)
		}
		if strings.Contains(raw, "Secret owner body") {
			t.Fatalf("response leaked unjoined wakeup body: %s", raw)
		}
	})

	t.Run("all=true includes visible threads, excludes private foreign thread, masks foreign author", func(t *testing.T) {
		resp, raw := callPulseAs(sessActor, "?all=true")
		if len(resp.ScheduledWakeups) != 3 {
			t.Fatalf("got %d wakeups, want 3: %+v", len(resp.ScheduledWakeups), resp.ScheduledWakeups)
		}
		second := resp.ScheduledWakeups[1]
		if second.SetBy == nil || *second.SetBy != "Alice · Codex" {
			t.Fatalf("foreign SetBy = %v, want Alice · Codex", second.SetBy)
		}
		if !second.Paused || second.Recurrence == nil {
			t.Fatalf("expected paused=true and non-nil recurrence, got %+v", second)
		}
		if strings.Contains(raw, "Private foreign thread") || strings.Contains(raw, "Never visible") {
			t.Fatalf("response leaked private foreign thread: %s", raw)
		}
	})

	t.Run("operator sees summary on unjoined owner thread in default scope and all=true", func(t *testing.T) {
		respDef, _ := callPulseAs(opActor, "")
		if len(respDef.ScheduledWakeups) != 3 || respDef.ScheduledWakeups[2].Summary == nil {
			t.Fatalf("operator default = %+v, want 3 wakeups with summary", respDef.ScheduledWakeups)
		}
		respAll, _ := callPulseAs(opActor, "?all=true")
		if len(respAll.ScheduledWakeups) != 3 {
			t.Fatalf("operator all=true got %d wakeups, want 3", len(respAll.ScheduledWakeups))
		}
	})

	t.Run("machine token alone sees no wakeups with default scope or all=true", func(t *testing.T) {
		callsBefore := wakeRepo.calls
		if resp, _ := callPulseAs(machActor, ""); len(resp.ScheduledWakeups) != 0 {
			t.Fatalf("machine default got %d wakeups, want 0", len(resp.ScheduledWakeups))
		}
		if resp, _ := callPulseAs(machActor, "?all=true"); len(resp.ScheduledWakeups) != 0 {
			t.Fatalf("machine all=true got %d wakeups, want 0", len(resp.ScheduledWakeups))
		}
		if wakeRepo.calls != callsBefore {
			t.Fatalf("machine actor queried wakeup repo %d times, want 0", wakeRepo.calls-callsBefore)
		}
	})

	t.Run("project=other filters to other project", func(t *testing.T) {
		resp, _ := callPulseAs(sessActor, "?project=other")
		if len(resp.ScheduledWakeups) != 1 || resp.ScheduledWakeups[0].ThreadID != 20 {
			t.Fatalf("got %+v, want only thread 20", resp.ScheduledWakeups)
		}
	})

	t.Run("thread=30 returns unjoined thread without summary", func(t *testing.T) {
		resp, _ := callPulseAs(sessActor, "?thread=30")
		if !slices.Equal(wakeRepo.queriedThreadIDs, []int64{30}) {
			t.Fatalf("queriedThreadIDs = %v, want [30]", wakeRepo.queriedThreadIDs)
		}
		if len(resp.ScheduledWakeups) != 1 || resp.ScheduledWakeups[0].ThreadID != 30 || resp.ScheduledWakeups[0].Summary != nil {
			t.Fatalf("got %+v, want thread 30 with nil summary", resp.ScheduledWakeups)
		}
	})

	t.Run("repo error records UnreadPartScheduledWakeups without failing pulse", func(t *testing.T) {
		wakeRepo.err = errors.New("db down")
		defer func() { wakeRepo.err = nil }()
		resp, _ := callPulseAs(sessActor, "?all=true")
		if !slices.Contains(resp.Unread, apiv3.UnreadPartScheduledWakeups) {
			t.Fatalf("Unread = %v, want %q", resp.Unread, apiv3.UnreadPartScheduledWakeups)
		}
	})
}
