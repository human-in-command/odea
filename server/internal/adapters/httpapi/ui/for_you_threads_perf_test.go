package ui

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubForYouThreadsRepo struct {
	openThreads  []uiports.UIForYouOpenThreadRow
	nextWakeups  map[int64]uiports.UIForYouNextWakeupRow
	lastVis      []uiports.UIForYouLastVisibleRow
	excerpts     []uiports.UIForYouExcerptRow
	sessionCalls int
	threadCalls  int
	sectionCalls int
}

func (s *stubForYouThreadsRepo) ListForYouSections(context.Context, int64, time.Time, time.Time) (uiports.UIForYouSectionsData, error) {
	s.sectionCalls++
	return uiports.UIForYouSectionsData{}, nil
}

func (s *stubForYouThreadsRepo) ListForYouItemThreads(context.Context, int64, []int64, []int64) (map[int64]int64, map[int64]int64, map[int64]string, error) {
	return nil, nil, nil, nil
}

func (s *stubForYouThreadsRepo) ListForYouHandoffMeta(context.Context, []int64) (map[int64]uiports.UIForYouHandoffMetaRow, error) {
	return map[int64]uiports.UIForYouHandoffMetaRow{}, nil
}

func (s *stubForYouThreadsRepo) ListForYouSessionCards(context.Context, int64) (uiports.UIForYouSessionCardsData, error) {
	s.sessionCalls++
	return uiports.UIForYouSessionCardsData{}, nil
}

func (s *stubForYouThreadsRepo) ListForYouOpenThreadCards(context.Context, int64) (uiports.UIForYouOpenThreadCardsData, error) {
	s.threadCalls++
	nw := s.nextWakeups
	if nw == nil {
		nw = map[int64]uiports.UIForYouNextWakeupRow{}
	}
	return uiports.UIForYouOpenThreadCardsData{
		Threads:     s.openThreads,
		NextWakeups: nw,
		LastVisible: s.lastVis,
		Excerpts:    s.excerpts,
	}, nil
}

type stubForYouViewsRepo struct {
	uiports.ViewsRepository
	data  uiports.UIForYouData
	calls int
}

func (s *stubForYouViewsRepo) GetForYou(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	s.calls++
	return s.data, nil
}

func (s *stubForYouViewsRepo) GetForYouWithoutAlerts(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	s.calls++
	return s.data, nil
}

type stubForYouActionsRepo struct {
	uiports.UIActionsRepository
}

func (s *stubForYouActionsRepo) ListOpenPermissionWaitCards(context.Context, int64) ([]uiports.PermissionWaitCard, error) {
	return nil, nil
}

type stubForYouLaunchConsentRepo struct {
	uiports.LaunchConsentRepository
}

func (s *stubForYouLaunchConsentRepo) ListConsentAwaitingInstallations(context.Context, int64) ([]uiports.ConsentInstallationRow, error) {
	return nil, nil
}

type spyPublicNameResolver struct {
	calls [][]int64
	names map[int64]domain.PublicAgentName
}

func (s *spyPublicNameResolver) ResolvePublicAgentNames(_ context.Context, agentIDs []int64, _ map[int64]int64) map[int64]domain.PublicAgentName {
	s.calls = append(s.calls, append([]int64(nil), agentIDs...))
	out := make(map[int64]domain.PublicAgentName, len(agentIDs))
	for _, id := range agentIDs {
		if pn, ok := s.names[id]; ok {
			out[id] = pn
		}
	}
	return out
}

func (s *spyPublicNameResolver) ResolveThreadAgentIDsByRefs(context.Context, int64, []string, []string) []int64 {
	return nil
}

func TestForYouThreadsBatchesPublicNameLookupsOnce(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	foreignLastAuthor := "secret-agent@private-box"
	ownLastAuthor := "own-agent@my-box"

	repo := &stubForYouThreadsRepo{
		openThreads: []uiports.UIForYouOpenThreadRow{
			{ID: 1, Subject: "Foreign thread", State: domain.ThreadStateOpen, LastActivity: now, LastMessageID: 10},
			{ID: 2, Subject: "Own thread", State: domain.ThreadStateOpen, LastActivity: now, LastMessageID: 20},
		},
		lastVis: []uiports.UIForYouLastVisibleRow{
			{ThreadID: 1, MessageID: 10, Kind: domain.MessageKindMessage, Author: &foreignLastAuthor, AgentID: 501, OwnerUserID: 99, AgentType: "claude-code"},
			{ThreadID: 2, MessageID: 20, Kind: domain.MessageKindMessage, Author: &ownLastAuthor, AgentID: 101, OwnerUserID: 1, AgentType: "codex"},
		},
		excerpts: []uiports.UIForYouExcerptRow{
			{ThreadID: 1, Author: "secret-agent@private-box", AgentID: 501, OwnerUserID: 99, AgentType: "claude-code", CreatedAt: now, Excerpt: "hi"},
			{ThreadID: 1, Author: "peer@other-box", AgentID: 502, OwnerUserID: 88, AgentType: "gemini", CreatedAt: now, Excerpt: "hello"},
			{ThreadID: 2, Author: "guest@gateway", AgentID: 503, OwnerUserID: 77, AgentType: "guest", CreatedAt: now, Excerpt: "guest msg"},
		},
	}
	spy := &spyPublicNameResolver{
		names: map[int64]domain.PublicAgentName{
			501: {Name: "Odea · Claude", Source: domain.PublicNameSourceSheet},
			502: {Name: "Partner · Gemini", Source: domain.PublicNameSourceFallback},
		},
	}

	svc := uiapp.NewService(uiapp.Stores{ForYouThreads: repo}, ports.NewFakeClock(now), "test")
	h := NewHandler(Deps{
		Clock: ports.NewFakeClock(now),
		UI:    svc,
		Reads: &httpx.ReadModel{
			PublicAgentNames: spy,
			NameCacheFrom:    httpx.RequestPublicNames,
		},
	})

	ctx := httpx.WithPublicNameCache(context.Background())
	threads := h.forYouThreads(ctx, domain.Actor{UserID: 1})

	if repo.threadCalls != 1 {
		t.Fatalf("ListForYouOpenThreadCards called %d times, want 1", repo.threadCalls)
	}
	if len(spy.calls) != 1 {
		t.Fatalf("ResolvePublicAgentNames called %d times (%v), want 1 batched call", len(spy.calls), spy.calls)
	}
	if len(spy.calls[0]) != 2 || spy.calls[0][0] != 501 || spy.calls[0][1] != 502 {
		t.Fatalf("resolved IDs = %v, want [501 502] (deduplicated foreign non-guest agents)", spy.calls[0])
	}
	if len(threads) != 2 {
		t.Fatalf("len(threads) = %d, want 2", len(threads))
	}
	if threads[0].LastMessageAuthor == nil || *threads[0].LastMessageAuthor != "Odea · Claude" {
		t.Fatalf("foreign last message author = %v, want Odea · Claude", threads[0].LastMessageAuthor)
	}
	if threads[1].LastMessageAuthor == nil || *threads[1].LastMessageAuthor != ownLastAuthor {
		t.Fatalf("own last message author = %v, want %q", threads[1].LastMessageAuthor, ownLastAuthor)
	}
	if len(threads[0].Excerpts) != 2 || threads[0].Excerpts[0].Author != "Odea · Claude" || threads[0].Excerpts[1].Author != "Partner · Gemini" {
		t.Fatalf("unexpected excerpts[0]: %+v", threads[0].Excerpts)
	}

	cached := h.reads().ResolvePublicAgentNames(ctx, []int64{501, 502}, nil)
	if len(spy.calls) != 1 {
		t.Fatalf("cached lookup triggered extra resolver call: %v", spy.calls)
	}
	if cached[501].Name != "Odea · Claude" || cached[502].Name != "Partner · Gemini" {
		t.Fatalf("cached names = %+v", cached)
	}
}

func TestForYouHandlerSingleCallPerConsolidatedRepoAndStageTimer(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	views := &stubForYouViewsRepo{}
	repo := &stubForYouThreadsRepo{}
	svc := uiapp.NewService(uiapp.Stores{
		Views:          views,
		ForYouSections: repo,
		ForYouThreads:  repo,
		Actions:        &stubForYouActionsRepo{},
		LaunchConsent:  &stubForYouLaunchConsentRepo{},
	}, clk, "test")

	h := NewHandler(Deps{
		Clock:   clk,
		DBReady: true,
		UI:      svc,
		Reads: &httpx.ReadModel{
			Clock: clk,
			UI:    &ovTestViews{},
		},
		LoadForYouProjectAlerts: func(context.Context, domain.Actor, []uiports.UIProjectAlert) []forYouProjectAlertJSON {
			time.Sleep(httpx.SlowRequestThreshold + 10*time.Millisecond)
			return nil
		},
	})

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	mw := httpx.RequestIDMiddleware(httpx.ObservabilityMiddleware(logger, nil, nil, nil)(http.HandlerFunc(h.handleUIForYou)))
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, operatorRequest("/api/v3/ui/for-you"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if views.calls != 1 || repo.threadCalls != 1 || repo.sectionCalls != 1 || repo.sessionCalls != 1 {
		t.Fatalf("unexpected repo call counts: views=%d threads=%d sections=%d sessions=%d, want all 1",
			views.calls, repo.threadCalls, repo.sectionCalls, repo.sessionCalls)
	}
	line := logs.String()
	for _, stage := range []string{"get_for_you", "project_alerts", "threads", "documents_decks", "sections", "spaces", "build_json", "unapproved_repos", "write_json"} {
		key := "stage_" + stage + "_ms="
		if got := strings.Count(line, key); got != 1 {
			t.Fatalf("stage %s count = %d, want 1 in log:\n%s", stage, got, line)
		}
	}
}
