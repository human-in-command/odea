package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type filingRecorder struct {
	ContentActionsBridge
	filed    []int64
	takenOut []int64
}

func (rec *filingRecorder) FileDocuments(_ context.Context, request FilingRequest) (FileDocumentsResult, error) {
	for _, deck := range request.Decks {
		rec.filed = append(rec.filed, deck.DeckID)
	}
	return FileDocumentsResult{}, nil
}

func (rec *filingRecorder) TakeOutUIDocuments(_ context.Context, _ int64, _ time.Time, _ bool, items []TakeOutDocumentItem) (TakeOutDocumentsResult, error) {
	for _, item := range items {
		rec.takenOut = append(rec.takenOut, item.DeckID)
	}
	return TakeOutDocumentsResult{}, nil
}

func TestFilingGesturesLeaveFirstDraftsUnknown(t *testing.T) {
	t.Parallel()
	bridge := &scopeTestBridge{fx: scopeTestFixtureSet{rows: []httpx.DeckInboxQueryRow{
		scopeTestRow(1, "read", func(row *httpx.DeckInboxQueryRow) { row.DeckState = "draft" }),
		scopeTestRow(2, "read", nil),
	}}}
	recorder := &filingRecorder{}
	handler := NewHandler(Deps{Content: bridge, ContentActions: recorder, DBReady: true, Clock: ports.NewFakeClock(scopeTestNow)})

	for name, gesture := range map[string]http.HandlerFunc{"file": handler.HandleUIFileDocuments, "unfile": handler.handleUIUnfileDocuments} {
		req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/documents/"+name, strings.NewReader(`{"ids":[1,2]}`))
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
		rec := httptest.NewRecorder()
		gesture(rec, req)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, `"unknown":[1]`) {
			t.Fatalf("%s: status=%d body=%s, want 200 with the draft unknown", name, rec.Code, body)
		}
	}
	if !reflect.DeepEqual(recorder.filed, []int64{2}) || !reflect.DeepEqual(recorder.takenOut, []int64{2}) {
		t.Fatalf("filed=%v takenOut=%v, want only deck 2", recorder.filed, recorder.takenOut)
	}
}

func TestFirstDraftListingFollowsThreadStateAndArchive(t *testing.T) {
	t.Parallel()
	draft := func(mutate func(*DeckInboxRow)) DeckInboxItem {
		row := DeckInboxRow{ID: 1, Audience: "human", DeckState: "draft", Round: 1, ThreadState: "open"}
		mutate(&row)
		item := DeckInboxItem{row: row}
		item.reader = domain.DeckReaderOf(item.readerInput(), scopeTestNow)
		return item
	}

	if open := draft(func(*DeckInboxRow) {}); open.reader.State != apiv3.DeckReaderInPreparation || !keepDeckView(open, "for_me") {
		t.Fatalf("draft of an open thread must be listed: %+v", open.reader)
	}
	closed := draft(func(row *DeckInboxRow) { row.ThreadState = "closed" })
	for _, view := range []string{"", "all", "for_me"} {
		if keepDeckView(closed, view) {
			t.Errorf("draft whose threads are closed must be absent from view=%q", view)
		}
	}
	archived := draft(func(row *DeckInboxRow) { row.ArchivedAt = scopeTestTime(-time.Hour) })
	if counts := countDeckViews([]DeckInboxItem{archived}); !keepDeckView(archived, "archived") || counts.Archived != 1 || counts.ForMe != 0 {
		t.Fatalf("archived draft must be listed and counted in archived only: %+v", counts)
	}
}
