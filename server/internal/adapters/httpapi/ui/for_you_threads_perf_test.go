package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubForYouThreadsRepo struct {
	openThreads []uiports.UIForYouOpenThreadRow
	lastVis     []uiports.UIForYouLastVisibleRow
	excerpts    []uiports.UIForYouExcerptRow
}

func (s *stubForYouThreadsRepo) ListForYouCompactions(context.Context, int64) ([]uiports.UIForYouCompactionRow, error) {
	return nil, nil
}

func (s *stubForYouThreadsRepo) ListForYouContextSessions(context.Context, int64) ([]uiports.UIForYouContextSessionRow, error) {
	return nil, nil
}

func (s *stubForYouThreadsRepo) ListForYouNextWakeups(context.Context, []int64) (map[int64]uiports.UIForYouNextWakeupRow, error) {
	return map[int64]uiports.UIForYouNextWakeupRow{}, nil
}

func (s *stubForYouThreadsRepo) ListForYouLastVisibleMessages(context.Context, []int64) ([]uiports.UIForYouLastVisibleRow, error) {
	return s.lastVis, nil
}

func (s *stubForYouThreadsRepo) ListForYouThreadExcerpts(context.Context, []int64) ([]uiports.UIForYouExcerptRow, error) {
	return s.excerpts, nil
}

func (s *stubForYouThreadsRepo) ListForYouOpenThreads(context.Context, int64) ([]uiports.UIForYouOpenThreadRow, error) {
	return s.openThreads, nil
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
