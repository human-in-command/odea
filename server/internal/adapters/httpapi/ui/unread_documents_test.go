package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// The stubs below embed their port interface and answer only what the documents
// list reads: one document row, no participant, no team, empty counts.

type documentsUnreadBridge struct {
	rows []httpx.DeckInboxQueryRow
}

func (b *documentsUnreadBridge) ListHumanSelfAgentIDs(context.Context, int64) (map[int64]struct{}, error) {
	return map[int64]struct{}{}, nil
}

func (b *documentsUnreadBridge) ListDeckInboxRows(context.Context, int64, *int64, []int64, domain.DeckInboxScope) ([]httpx.DeckInboxQueryRow, error) {
	return b.rows, nil
}

func (b *documentsUnreadBridge) LoadDeckToReviewCounts(context.Context, []int64) (map[int64]int, error) {
	return map[int64]int{}, nil
}

func (b *documentsUnreadBridge) LoadDeckNewsBulk(context.Context, int64, []int64, map[int64]struct{}) (map[int64]httpx.DeckNewsCounts, error) {
	return map[int64]httpx.DeckNewsCounts{}, nil
}

func (b *documentsUnreadBridge) ListVisibleDeckThreadsBulk(context.Context, int64, []int64) (map[int64][]domain.DeckThreadLink, error) {
	return map[int64][]domain.DeckThreadLink{}, nil
}

func (b *documentsUnreadBridge) LoadDeckPreviewsBulk(context.Context, []int64) (map[int64]httpx.DeckPreview, error) {
	return map[int64]httpx.DeckPreview{}, nil
}

func (b *documentsUnreadBridge) GetDeckBlocks(context.Context, domain.Actor, int64, int64, bool) ([]httpx.BlockResponse, bool) {
	return nil, false
}

func (b *documentsUnreadBridge) DeckReadings(context.Context, []domain.DeckReadingInput, map[int64]domain.Deck, time.Time) (map[int64]domain.DeckReading, error) {
	return map[int64]domain.DeckReading{}, nil
}

// unreadableDocumentContexts marks the document's thread unreadable and names the failed read.
func unreadableDocumentContexts(_ context.Context, _ int64, threadIDs []int64) map[int64]httpx.ThreadContext {
	out := make(map[int64]httpx.ThreadContext, len(threadIDs))
	for _, id := range threadIDs {
		out[id] = httpx.ThreadContext{
			Spaces: domain.SpaceSet{Unreadable: true},
			Unread: []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex},
		}
	}
	return out
}

func documentsUnreadRow() httpx.DeckInboxQueryRow {
	return httpx.DeckInboxQueryRow{
		ID:                  11,
		ThreadID:            1,
		ThreadSubject:       "a thread",
		OriginThreadID:      1,
		OriginThreadSubject: "a thread",
		Title:               "a document",
		Nature:              "read",
		Audience:            "human",
		DeckState:           "published",
		Round:               1,
		CreatedAt:           time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC),
		ThreadState:         "open",
		Author:              "author",
	}
}

func documentsUnreadHandler(t *testing.T) *Handler {
	t.Helper()
	clk := ports.NewFakeClock(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	return NewHandler(Deps{
		Clock: clk,
		Reads: &httpx.ReadModel{
			Clock:        clk,
			LoadContexts: unreadableDocumentContexts,
		},
		Content: &documentsUnreadBridge{rows: []httpx.DeckInboxQueryRow{documentsUnreadRow()}},
	})
}

// The documents page puts the project index down and reads `unread` in the JSON
// the handler renders: under a space filter the document is hidden and named,
// without a filter it stays and is named.
func TestDocumentsNamesAnUnreadProjectIndex(t *testing.T) {
	cases := []struct {
		name  string
		query string
		items int
	}{
		{"space filter", "/api/v3/ui/documents?context=work", 0},
		{"no filter", "/api/v3/ui/documents", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := documentsUnreadHandler(t)
			req := httptest.NewRequest(http.MethodGet, c.query, nil)
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{},
				domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
			rec := httptest.NewRecorder()
			h.HandleUIListDocumentsParity(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var payload struct {
				Items  []DeckInboxItemJSON `json:"items"`
				Unread []apiv3.UnreadPart  `json:"unread"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode %s: %v", rec.Body.String(), err)
			}
			if len(payload.Items) != c.items {
				t.Fatalf("items = %d, want %d (body=%s)", len(payload.Items), c.items, rec.Body.String())
			}
			if len(payload.Unread) != 1 || payload.Unread[0] != apiv3.UnreadPartProjectIndex {
				t.Fatalf("unread = %v, want [project_index]", payload.Unread)
			}
		})
	}
}

func (*documentsUnreadBridge) VersionsReadUnderADraft(context.Context, []domain.Deck) (map[int64]domain.Deck, error) {
	return nil, nil
}

func (*documentsUnreadBridge) DeckPreviewOf([]domain.Block) httpx.DeckPreview {
	return httpx.DeckPreview{}
}
