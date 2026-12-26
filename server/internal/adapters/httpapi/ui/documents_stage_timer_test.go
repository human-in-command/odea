package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type docPerfStubContent struct {
	rows               []httpx.DeckInboxQueryRow
	listRowsHook       func()
	readUnderDraft     map[int64]domain.Deck
	previewOf          map[int64]httpx.DeckPreview
	toReviewByDeck     map[int64]int
	previewsByDeck     map[int64]httpx.DeckPreview
	selfAgentCalls     int
	toReviewCalls      [][]int64
	previewBulkCalls   [][]int64
	listNewsCalls      int
	attachedCalls      int
}

func (s *docPerfStubContent) ListHumanSelfAgentIDs(context.Context, int64) (map[int64]struct{}, error) {
	s.selfAgentCalls++
	return map[int64]struct{}{}, nil
}

func (s *docPerfStubContent) ListDeckInboxRows(context.Context, int64, *int64, []int64, domain.DeckInboxScope) ([]httpx.DeckInboxQueryRow, error) {
	if s.listRowsHook != nil {
		s.listRowsHook()
	}
	return s.rows, nil
}

func (s *docPerfStubContent) LoadDeckToReviewCounts(_ context.Context, deckIDs []int64) (map[int64]int, error) {
	cp := append([]int64(nil), deckIDs...)
	s.toReviewCalls = append(s.toReviewCalls, cp)
	out := make(map[int64]int, len(deckIDs))
	for _, id := range deckIDs {
		if v, ok := s.toReviewByDeck[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

func (s *docPerfStubContent) LoadDeckNewsBulk(context.Context, int64, []int64, map[int64]struct{}) (map[int64]httpx.DeckNewsCounts, error) {
	s.listNewsCalls++
	return map[int64]httpx.DeckNewsCounts{}, nil
}

func (s *docPerfStubContent) ListVisibleDeckThreadsBulk(context.Context, int64, []int64) (map[int64][]domain.DeckThreadLink, error) {
	s.attachedCalls++
	return map[int64][]domain.DeckThreadLink{}, nil
}

func (s *docPerfStubContent) LoadDeckPreviewsBulk(_ context.Context, deckIDs []int64) (map[int64]httpx.DeckPreview, error) {
	cp := append([]int64(nil), deckIDs...)
	s.previewBulkCalls = append(s.previewBulkCalls, cp)
	out := make(map[int64]httpx.DeckPreview, len(deckIDs))
	for _, id := range deckIDs {
		if p, ok := s.previewsByDeck[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func (s *docPerfStubContent) GetDeckBlocks(context.Context, domain.Actor, int64, int64, bool) ([]httpx.BlockResponse, bool) {
	return nil, false
}

func (s *docPerfStubContent) DeckWaits(context.Context, []domain.Deck, map[int64]bool, map[int64]domain.Deck) (map[int64]domain.DeckWait, error) {
	return map[int64]domain.DeckWait{}, nil
}

func (s *docPerfStubContent) VersionsReadUnderADraft(context.Context, []domain.Deck) (map[int64]domain.Deck, error) {
	return s.readUnderDraft, nil
}

func (s *docPerfStubContent) DeckPreviewOf(blocks []domain.Block) httpx.DeckPreview {
	if len(blocks) > 0 {
		if p, ok := s.previewOf[blocks[0].DeckID]; ok {
			return p
		}
	}
	return httpx.DeckPreview{}
}

func TestUIListDocumentsStageTimerMarksEachStageOnce(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	content := &docPerfStubContent{
		rows: []httpx.DeckInboxQueryRow{
			{
				ID:                  11,
				ThreadID:            101,
				ThreadSubject:       "Perf thread",
				OriginThreadID:      101,
				OriginThreadSubject: "Perf thread",
				Title:               "Doc A",
				Nature:              "read",
				Audience:            "human",
				DeckState:           "published",
				Round:               1,
				CreatedAt:           now.Add(-time.Hour),
				ThreadState:         "open",
				Author:              "agent",
			},
		},
		listRowsHook: func() {
			time.Sleep(httpx.SlowRequestThreshold + 10*time.Millisecond)
		},
	}
	h := NewHandler(Deps{
		Clock:   clk,
		Content: content,
		Reads: &httpx.ReadModel{
			Clock: clk,
			LoadContexts: func(_ context.Context, _ int64, threadIDs []int64) map[int64]httpx.ThreadContext {
				out := make(map[int64]httpx.ThreadContext, len(threadIDs))
				for _, id := range threadIDs {
					out[id] = httpx.ThreadContext{Spaces: domain.SpaceSet{AllSpaces: true}}
				}
				return out
			},
		},
	})

	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	mw := httpx.RequestIDMiddleware(httpx.ObservabilityMiddleware(logger, nil, nil, nil)(http.HandlerFunc(h.HandleUIListDocumentsParity)))
	req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/documents?view=for_me&limit=10", nil)
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	line := logs.String()
	for _, stage := range []string{"load_items", "filter_context", "render_page", "write_json"} {
		key := "stage_" + stage + "_ms="
		if got := strings.Count(line, key); got != 1 {
			t.Fatalf("stage %s count = %d, want 1 in log:\n%s", stage, got, line)
		}
		qKey := "stage_" + stage + "_queries="
		if got := strings.Count(line, qKey); got != 1 {
			t.Fatalf("stage %s queries count = %d, want 1 in log:\n%s", stage, got, line)
		}
	}
	if strings.Contains(line, "stage_load_items_ms=0 ") {
		t.Fatalf("stage_load_items_ms was zeroed out in log:\n%s", line)
	}
	for _, attr := range []string{"db_round_trips=", "view=for_me", "limit=10", "context_mode=all", "items=1", "filtered=1", "page_items=1"} {
		if !strings.Contains(line, attr) {
			t.Fatalf("missing %q in log:\n%s", attr, line)
		}
	}
}

func TestUIListDocumentsSkipsRedundantRoundTrips(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)

	t.Run("empty_rows_skips_self_agents_and_previews", func(t *testing.T) {
		content := &docPerfStubContent{}
		h := NewHandler(Deps{
			Clock:   clk,
			Content: content,
			Reads: &httpx.ReadModel{
				Clock: clk,
				LoadContexts: func(_ context.Context, _ int64, _ []int64) map[int64]httpx.ThreadContext {
					t.Fatal("LoadContexts should not be called when there are no items")
					return nil
				},
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/documents?context=work", nil)
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
		rec := httptest.NewRecorder()
		h.HandleUIListDocumentsParity(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if content.selfAgentCalls != 0 {
			t.Fatalf("selfAgentCalls = %d, want 0", content.selfAgentCalls)
		}
		if len(content.previewBulkCalls) != 0 {
			t.Fatalf("previewBulkCalls = %v, want empty", content.previewBulkCalls)
		}
	})

	t.Run("drafted_decks_skip_to_review_and_preview_queries", func(t *testing.T) {
		content := &docPerfStubContent{
			rows: []httpx.DeckInboxQueryRow{
				{
					ID:                  10,
					ThreadID:            100,
					ThreadSubject:       "Drafted thread",
					OriginThreadID:      100,
					OriginThreadSubject: "Drafted thread",
					Title:               "Draft v2",
					Nature:              "decide",
					Audience:            "human",
					DeckState:           "draft",
					Round:               2,
					CreatedAt:           now.Add(-2 * time.Hour),
					ThreadState:         "open",
					Author:              "agent",
				},
				{
					ID:                  20,
					ThreadID:            100,
					ThreadSubject:       "Published thread",
					OriginThreadID:      100,
					OriginThreadSubject: "Published thread",
					Title:               "Published v1",
					Nature:              "decide",
					Audience:            "human",
					DeckState:           "published",
					Round:               1,
					CreatedAt:           now.Add(-time.Hour),
					ThreadState:         "open",
					Author:              "agent",
				},
			},
			readUnderDraft: map[int64]domain.Deck{
				10: {
					ID:     10,
					Title:  "Read v1",
					Nature: "decide",
					Blocks: []domain.Block{
						{DeckID: 10, Type: "text", Choices: []domain.DeckChoice{{Key: "approve", Label: "Approve"}, {Key: "reject", Label: "Reject"}}},
					},
				},
			},
			previewOf: map[int64]httpx.DeckPreview{
				10: {Excerpt: "From v1", HasText: true},
			},
			toReviewByDeck: map[int64]int{20: 3},
			previewsByDeck: map[int64]httpx.DeckPreview{
				20: {Excerpt: "From v1 published", HasText: true},
			},
		}
		h := NewHandler(Deps{
			Clock:   clk,
			Content: content,
			Reads: &httpx.ReadModel{
				Clock: clk,
				LoadContexts: func(_ context.Context, _ int64, threadIDs []int64) map[int64]httpx.ThreadContext {
					out := make(map[int64]httpx.ThreadContext, len(threadIDs))
					for _, id := range threadIDs {
						out[id] = httpx.ThreadContext{Spaces: domain.SpaceSet{AllSpaces: true}}
					}
					return out
				},
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/documents", nil)
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
		rec := httptest.NewRecorder()
		h.HandleUIListDocumentsParity(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}

		if len(content.toReviewCalls) != 1 || !slices.Equal(content.toReviewCalls[0], []int64{20}) {
			t.Fatalf("toReviewCalls = %v, want [[20]]", content.toReviewCalls)
		}
		if len(content.previewBulkCalls) != 1 || !slices.Equal(content.previewBulkCalls[0], []int64{20}) {
			t.Fatalf("previewBulkCalls = %v, want [[20]]", content.previewBulkCalls)
		}

		var payload DeckInboxPageJSON
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if len(payload.Items) != 2 {
			t.Fatalf("items = %d, want 2", len(payload.Items))
		}
		byID := map[int64]DeckInboxItemJSON{}
		for _, it := range payload.Items {
			byID[it.ID] = it
		}
		if byID[10].Title != "Read v1" || byID[10].ToReview != 1 || byID[10].Excerpt != "From v1" {
			t.Fatalf("drafted item mismatch: %+v", byID[10])
		}
		if byID[20].ToReview != 3 || byID[20].Excerpt != "From v1 published" {
			t.Fatalf("published item mismatch: %+v", byID[20])
		}
	})
}
