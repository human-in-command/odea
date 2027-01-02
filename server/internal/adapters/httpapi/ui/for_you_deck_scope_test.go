package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/reqcache"
)

var scopeTestNow = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

func scopeTestTime(d time.Duration) *time.Time {
	t := scopeTestNow.Add(d)
	return &t
}

func scopeTestRow(id int64, nature string, mutate func(*httpx.DeckInboxQueryRow)) httpx.DeckInboxQueryRow {
	r := httpx.DeckInboxQueryRow{
		ID:                  id,
		ThreadID:            1,
		ThreadSubject:       "thread",
		OriginThreadID:      1,
		OriginThreadSubject: "thread",
		Title:               "deck",
		Nature:              nature,
		Audience:            "human",
		DeckState:           "ready",
		Round:               1,
		CreatedAt:           scopeTestNow.Add(-time.Hour),
		ThreadState:         "open",
		Author:              "author",
	}
	if mutate != nil {
		mutate(&r)
	}
	return r
}

type scopeTestFixtureSet struct {
	rows     []httpx.DeckInboxQueryRow
	toReview map[int64]int
	news     map[int64]DeckNews
}

func scopeTestFixture() scopeTestFixtureSet {
	fx := scopeTestFixtureSet{toReview: map[int64]int{}, news: map[int64]DeckNews{}}
	add := func(r httpx.DeckInboxQueryRow) { fx.rows = append(fx.rows, r) }
	opened := func(r *httpx.DeckInboxQueryRow) { r.OpenedAt = scopeTestTime(-time.Minute) }
	filed := func(r *httpx.DeckInboxQueryRow) {
		opened(r)
		r.FiledAt = scopeTestTime(-time.Minute)
	}

	add(scopeTestRow(1, "read", nil))
	add(scopeTestRow(2, "read", opened))
	add(scopeTestRow(3, "read", opened))
	fx.news[3] = DeckNews{Added: 1}
	add(scopeTestRow(4, "read", filed))
	add(scopeTestRow(5, "read", filed))
	fx.news[5] = DeckNews{Modified: 1}
	add(scopeTestRow(6, "read", func(r *httpx.DeckInboxQueryRow) { r.ArchivedAt = scopeTestTime(-time.Hour) }))
	add(scopeTestRow(7, "read", func(r *httpx.DeckInboxQueryRow) { r.Audience = "agents" }))
	add(scopeTestRow(8, "read", func(r *httpx.DeckInboxQueryRow) { r.DeckState = "reviewed" }))
	add(scopeTestRow(9, "read", func(r *httpx.DeckInboxQueryRow) {
		opened(r)
		r.ThreadState = "closed"
		r.ThreadClosedAt = scopeTestTime(-30 * 24 * time.Hour)
	}))
	add(scopeTestRow(10, "decide", opened))
	add(scopeTestRow(11, "decide", opened))
	fx.toReview[11] = 2
	add(scopeTestRow(12, "decide", func(r *httpx.DeckInboxQueryRow) {
		opened(r)
		r.ArchivedAt = scopeTestTime(-time.Hour)
	}))
	fx.toReview[12] = 1
	add(scopeTestRow(13, "decide", func(r *httpx.DeckInboxQueryRow) {
		opened(r)
		r.DeckState = "reviewed"
	}))
	fx.toReview[13] = 1
	add(scopeTestRow(14, "decide", filed))
	fx.toReview[14] = 1
	add(scopeTestRow(15, "decide", func(r *httpx.DeckInboxQueryRow) {
		opened(r)
		r.Audience = "agents"
	}))
	fx.toReview[15] = 1
	add(scopeTestRow(16, "read", nil))
	fx.toReview[16] = 1
	for i := int64(0); i < 25; i++ {
		add(scopeTestRow(100+i, "read", nil))
	}
	for i := int64(0); i < 55; i++ {
		id := 200 + i
		add(scopeTestRow(id, "decide", opened))
		fx.toReview[id] = 1
	}
	return fx
}

func scopeTestKeeps(r httpx.DeckInboxQueryRow) bool {
	return r.ArchivedAt == nil && r.Audience != "agents" && r.DeckState != "reviewed"
}

func scopeTestSelect(rows []httpx.DeckInboxQueryRow, toReview map[int64]int, news map[int64]DeckNews) (docs, decks []int64) {
	deckRows := make([]DeckInboxRow, 0, len(rows))
	for _, r := range rows {
		deckRows = append(deckRows, deckInboxRowFromPort(r))
	}
	items := assembleDeckInboxItems(deckRows, toReview, news, map[int64][]domain.DeckThreadLink{})
	for i := range items {
		items[i].reader = scopeTestReader(items[i].readerInput(), toReview[items[i].row.ID])
	}
	sortDeckInboxItems(items)
	docItems, deckItems := selectForYouDeckItems(items)
	return scopeTestItemIDs(docItems), scopeTestItemIDs(deckItems)
}

func scopeTestReader(in domain.DeckReaderInput, panels int) domain.DeckReader {
	for range panels {
		in.Panels = append(in.Panels, domain.Block{Choices: []domain.DeckChoice{{Key: "a", Label: "A"}}})
	}
	return domain.DeckReaderOf(in, scopeTestNow)
}

func scopeTestItemIDs(items []DeckInboxItem) []int64 {
	out := make([]int64, 0, len(items))
	for _, it := range items {
		out = append(out, it.row.ID)
	}
	return out
}

func scopeTestJSONIDs(items []DeckInboxItemJSON) []int64 {
	out := make([]int64, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func scopeTestKeptRows(rows []httpx.DeckInboxQueryRow) []httpx.DeckInboxQueryRow {
	var kept []httpx.DeckInboxQueryRow
	for _, r := range rows {
		if scopeTestKeeps(r) {
			kept = append(kept, r)
		}
	}
	return kept
}

func scopeTestSorted(ids []int64) []int64 {
	out := append([]int64(nil), ids...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func TestForYouScopeNeverChangesTheJudgeResult(t *testing.T) {
	fx := scopeTestFixture()
	allDocs, allDecks := scopeTestSelect(fx.rows, fx.toReview, fx.news)
	keptDocs, keptDecks := scopeTestSelect(scopeTestKeptRows(fx.rows), fx.toReview, fx.news)
	if !reflect.DeepEqual(allDocs, keptDocs) {
		t.Fatalf("documents differ after the scope: all %v, kept %v", allDocs, keptDocs)
	}
	if !reflect.DeepEqual(allDecks, keptDecks) {
		t.Fatalf("decks differ after the scope: all %v, kept %v", allDecks, keptDecks)
	}
	if len(allDocs) != forYouDocumentsMax || len(allDecks) != forYouDecksMax {
		t.Fatalf("fixture must reach both caps: documents %d, decks %d", len(allDocs), len(allDecks))
	}
}

func TestForYouScopeDropsOnlyWhatTheJudgeDrops(t *testing.T) {
	fx := scopeTestFixture()
	docs, decks := scopeTestSelect(fx.rows, fx.toReview, fx.news)
	selected := map[int64]bool{}
	for _, id := range append(append([]int64(nil), docs...), decks...) {
		selected[id] = true
	}
	for _, r := range fx.rows {
		if !scopeTestKeeps(r) && selected[r.ID] {
			t.Fatalf("scope drops deck %d that the judge shows", r.ID)
		}
	}
	for _, id := range []int64{4, 9, 14} {
		for _, r := range fx.rows {
			if r.ID == id && !scopeTestKeeps(r) {
				t.Fatalf("scope drops filed deck %d, which must come back when it changes", id)
			}
		}
	}
}

func TestForYouFiledDeckComesBackWhenChanged(t *testing.T) {
	filed := func(r *httpx.DeckInboxQueryRow) {
		r.OpenedAt = scopeTestTime(-time.Minute)
		r.FiledAt = scopeTestTime(-time.Minute)
	}
	rows := []httpx.DeckInboxQueryRow{
		scopeTestRow(4, "read", filed),
		scopeTestRow(5, "read", filed),
	}
	docs, decks := scopeTestSelect(rows, map[int64]int{}, map[int64]DeckNews{5: {Modified: 1}})
	if !reflect.DeepEqual(docs, []int64{5}) || len(decks) != 0 {
		t.Fatalf("want only the changed filed deck 5, got documents %v, decks %v", docs, decks)
	}
}

func TestForYouQueriesOnlyTheDecksTheScopeKeeps(t *testing.T) {
	fx := scopeTestFixture()
	bridge := &scopeTestBridge{fx: fx}
	h := NewHandler(Deps{Content: bridge})

	docs, decks := h.loadForYouDocumentsAndDecks(context.Background(), 7, scopeTestNow)
	wantDocs, wantDecks := scopeTestSelect(fx.rows, fx.toReview, fx.news)
	if got := scopeTestJSONIDs(docs); !reflect.DeepEqual(got, wantDocs) {
		t.Fatalf("documents: want %v, got %v", wantDocs, got)
	}
	if got := scopeTestJSONIDs(decks); !reflect.DeepEqual(got, wantDecks) {
		t.Fatalf("decks: want %v, got %v", wantDecks, got)
	}
	if !reflect.DeepEqual(bridge.scopes, []domain.DeckInboxScope{domain.DeckInboxScopeForYou}) {
		t.Fatalf("store scope: want for_you, got %v", bridge.scopes)
	}
	var keptIDs []int64
	for _, r := range scopeTestKeptRows(fx.rows) {
		keptIDs = append(keptIDs, r.ID)
	}
	for name, got := range map[string][]int64{"to review": bridge.toReviewIDs, "news": bridge.newsIDs, "attached threads": bridge.attachedIDs} {
		if !reflect.DeepEqual(scopeTestSorted(got), scopeTestSorted(keptIDs)) {
			t.Fatalf("%s queried for %v, want the kept decks %v", name, got, keptIDs)
		}
	}
	wantPreviews := append(append([]int64(nil), wantDocs...), wantDecks...)
	if !reflect.DeepEqual(scopeTestSorted(bridge.previewIDs), scopeTestSorted(wantPreviews)) {
		t.Fatalf("previews queried for %v, want the shown decks %v", bridge.previewIDs, wantPreviews)
	}
}

// A deck waiting for the human stays a decision, even with every choice set, until its answer
// is sent or all its threads close; a document to read never is.
func TestForYouListsEveryWaitingDeckAsADeck(t *testing.T) {
	question := "Which layout?"
	ready := func(r *httpx.DeckInboxQueryRow) {
		r.DeckState = "ready"
		r.ReadyAt = scopeTestTime(-time.Hour)
	}
	bridge := &scopeTestBridge{
		fx: scopeTestFixtureSet{
			rows: []httpx.DeckInboxQueryRow{
				scopeTestRow(1, "decide", ready),
				scopeTestRow(2, "decide", ready),
				scopeTestRow(3, "decide", func(r *httpx.DeckInboxQueryRow) { r.DeckState = "reviewed" }),
				scopeTestRow(4, "read", ready),
				scopeTestRow(5, "read", func(r *httpx.DeckInboxQueryRow) {
					ready(r)
					r.Question = &question
				}),
				scopeTestRow(6, "decide", func(r *httpx.DeckInboxQueryRow) {
					ready(r)
					r.ThreadState = "closed"
					r.ThreadClosedAt = scopeTestTime(-time.Hour)
				}),
			},
			toReview: map[int64]int{1: 2},
		},
		waits: map[int64]domain.DeckWait{
			1: {Turn: domain.DeckTurnHuman, Decisions: 2},
			2: {Turn: domain.DeckTurnHuman, Decisions: 3},
			4: {Turn: domain.DeckTurnNone},
			5: {Turn: domain.DeckTurnHuman, Decisions: 1},
			6: {Turn: domain.DeckTurnHuman, Decisions: 1},
		},
	}
	h := NewHandler(Deps{Content: bridge})

	docs, decks := h.loadForYouDocumentsAndDecks(context.Background(), 7, scopeTestNow)

	if got := scopeTestSorted(scopeTestJSONIDs(decks)); !reflect.DeepEqual(got, []int64{1, 2, 5}) {
		t.Fatalf("decks: want 1, 2 and 5, got %v", got)
	}
	if got := scopeTestJSONIDs(docs); !reflect.DeepEqual(got, []int64{4}) {
		t.Fatalf("documents: want 4, got %v", got)
	}
	for _, d := range decks {
		if d.Turn != domain.DeckTurnHuman || d.ReadyAt == nil {
			t.Fatalf("deck %d: turn and delivery date expected, got %+v", d.ID, d)
		}
		if want := bridge.waits[d.ID].Decisions; d.Decisions != want {
			t.Fatalf("deck %d: decisions want %d, got %d", d.ID, want, d.Decisions)
		}
	}
	if bridge.waitReads != 1 {
		t.Fatalf("turns read %d times, want one read for all the decks", bridge.waitReads)
	}
	if got := scopeTestSorted(bridge.waitIDs); !reflect.DeepEqual(got, []int64{1, 2, 4, 5, 6}) {
		t.Fatalf("turns read for %v, want every deck the store returns (1, 2, 4, 5 and 6)", got)
	}
}

func TestDocumentsScopeKeepsEveryRow(t *testing.T) {
	fx := scopeTestFixture()
	bridge := &scopeTestBridge{fx: fx}
	h := NewHandler(Deps{Content: bridge})

	items, err := h.LoadDeckInboxItems(context.Background(), 7, scopeTestNow, nil, nil, domain.DeckInboxScopeAll)
	if err != nil {
		t.Fatalf("LoadDeckInboxItems: %v", err)
	}
	if !reflect.DeepEqual(bridge.scopes, []domain.DeckInboxScope{domain.DeckInboxScopeAll}) {
		t.Fatalf("store scope: want all, got %v", bridge.scopes)
	}
	var got, want []int64
	for _, it := range items {
		got = append(got, it.row.ID)
	}
	for _, r := range fx.rows {
		want = append(want, r.ID)
	}
	if !reflect.DeepEqual(scopeTestSorted(got), scopeTestSorted(want)) {
		t.Fatalf("documents screen rows: want %d rows, got %d", len(want), len(got))
	}
}

func TestHandleUIListDocumentsEnablesDeckInboxCache(t *testing.T) {
	t.Parallel()
	var sawCache bool
	bridge := &scopeTestBridge{
		fx: scopeTestFixtureSet{rows: []httpx.DeckInboxQueryRow{scopeTestRow(1, "read", nil)}},
		onListInbox: func(ctx context.Context) {
			sawCache = reqcache.DeckInboxFrom(ctx) != nil
		},
	}
	handler := NewHandler(Deps{
		Clock:   ports.NewFakeClock(scopeTestNow),
		Content: bridge,
		Reads: &httpx.ReadModel{
			Clock: ports.NewFakeClock(scopeTestNow),
			LoadContexts: func(context.Context, int64, []int64) map[int64]httpx.ThreadContext {
				return map[int64]httpx.ThreadContext{}
			},
		},
	})
	rec := httptest.NewRecorder()
	handler.HandleUIListDocumentsParity(rec, operatorRequest("/api/v3/ui/documents?view=all&limit=50"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !sawCache {
		t.Fatal("HandleUIListDocumentsParity must enable reqcache.WithDeckInbox on the request context")
	}
}

func TestForYouTightenedSQLScopeParityWithJudge(t *testing.T) {
	t.Parallel()
	opened := func(row *httpx.DeckInboxQueryRow) { row.OpenedAt = scopeTestTime(-time.Minute) }
	filed := func(row *httpx.DeckInboxQueryRow) {
		opened(row)
		row.FiledAt = scopeTestTime(-time.Minute)
	}
	roundOne := 1
	fixture := scopeTestFixtureSet{
		toReview: map[int64]int{
			21: 1,
			24: 1,
			25: 1,
			26: 1,
			27: 1,
		},
		news: map[int64]DeckNews{
			19: {Modified: 1},
			22: {Added: 1},
		},
		rows: []httpx.DeckInboxQueryRow{
			scopeTestRow(18, "read", filed),
			scopeTestRow(19, "read", filed),
			scopeTestRow(20, "read", func(row *httpx.DeckInboxQueryRow) {
				filed(row)
				row.ReadyAt = scopeTestTime(-10 * time.Second)
			}),
			scopeTestRow(21, "read", opened),
			scopeTestRow(22, "read", opened),
			scopeTestRow(23, "read", opened),
			scopeTestRow(24, "read", func(row *httpx.DeckInboxQueryRow) {
				opened(row)
				row.DeckState = "reviewed"
				row.ReviewedAt = scopeTestTime(-2 * time.Minute)
				row.DismissedAt = scopeTestTime(-time.Minute)
			}),
			scopeTestRow(25, "read", func(row *httpx.DeckInboxQueryRow) {
				opened(row)
				row.DeckState = "reviewed"
				row.ReviewedAt = scopeTestTime(-2 * time.Minute)
				row.DismissedAt = scopeTestTime(-time.Minute)
				row.ThreadState = "closed"
				row.ThreadClosedAt = scopeTestTime(-time.Minute)
			}),
			scopeTestRow(26, "decide", func(row *httpx.DeckInboxQueryRow) {
				opened(row)
				row.ThreadState = "closed"
				row.ThreadClosedAt = scopeTestTime(-time.Minute)
			}),
			scopeTestRow(27, "decide", opened),
			scopeTestRow(28, "decide", func(row *httpx.DeckInboxQueryRow) {
				filed(row)
				row.DeckState = "draft"
				row.Round = 2
				row.AnsweredRound = &roundOne
			}),
		},
	}

	sqlScopeKeeps := func(row httpx.DeckInboxQueryRow) bool {
		if row.ArchivedAt != nil || row.Audience == "agents" || (row.DeckState == "draft" && row.Round <= 1) {
			return false
		}
		if row.DeckState == "reviewed" {
			takenOut := row.FiledAt == nil && row.DismissedAt != nil &&
				(row.ReviewedAt == nil || !row.DismissedAt.Before(*row.ReviewedAt)) &&
				(row.AnsweredRound == nil || *row.AnsweredRound != row.Round) &&
				row.ThreadState == "open"
			if !takenOut {
				return false
			}
		}
		if row.Nature == "decide" && row.DeckState != "draft" && row.ThreadState != "open" {
			return false
		}
		hasNews := fixture.news[row.ID].HasAny()
		if row.FiledAt != nil {
			newerReady := row.DeckState == "ready" && row.ReadyAt != nil && row.ReadyAt.After(*row.FiledAt)
			if !newerReady && (row.DeckState == "draft" || !hasNews) {
				return false
			}
		}
		if row.Nature != "decide" && row.DeckState != "draft" && row.OpenedAt != nil {
			newerReady := row.ReadyAt != nil && row.OpenedAt.Before(*row.ReadyAt)
			hasChoices := fixture.toReview[row.ID] > 0
			if !newerReady && !hasNews && !hasChoices {
				return false
			}
		}
		return true
	}

	var filtered []httpx.DeckInboxQueryRow
	for _, row := range fixture.rows {
		if sqlScopeKeeps(row) {
			filtered = append(filtered, row)
		}
	}
	allDocs, allDecks := scopeTestSelect(fixture.rows, fixture.toReview, fixture.news)
	keptDocs, keptDecks := scopeTestSelect(filtered, fixture.toReview, fixture.news)
	if !reflect.DeepEqual(allDocs, keptDocs) || !reflect.DeepEqual(allDecks, keptDecks) {
		t.Fatalf("parity mismatch: all=(%v, %v), kept=(%v, %v)", allDocs, allDecks, keptDocs, keptDecks)
	}
	keptSet := map[int64]bool{}
	for _, row := range filtered {
		keptSet[row.ID] = true
	}
	for _, dropped := range []int64{18, 23, 25, 26, 28} {
		if keptSet[dropped] {
			t.Errorf("deck %d should be filtered out by tightened for_you scope", dropped)
		}
	}
}

// scopeTestBridge serves the fixture and applies the for_you filter the way the store does.
type scopeTestBridge struct {
	fx          scopeTestFixtureSet
	scopes      []domain.DeckInboxScope
	toReviewIDs []int64
	newsIDs     []int64
	attachedIDs []int64
	previewIDs  []int64
	waitReads   int
	waitIDs     []int64
	waits       map[int64]domain.DeckWait
	onListInbox func(context.Context)
}

func (b *scopeTestBridge) ListHumanSelfAgentIDs(_ context.Context, _ int64) (map[int64]struct{}, error) {
	return map[int64]struct{}{}, nil
}

func (b *scopeTestBridge) ListDeckInboxRows(ctx context.Context, _ int64, _ *int64, _ []int64, scope domain.DeckInboxScope) ([]httpx.DeckInboxQueryRow, error) {
	if b.onListInbox != nil {
		b.onListInbox(ctx)
	}
	b.scopes = append(b.scopes, scope)
	if scope == domain.DeckInboxScopeForYou {
		return scopeTestKeptRows(b.fx.rows), nil
	}
	return b.fx.rows, nil
}

func (b *scopeTestBridge) LoadDeckToReviewCounts(_ context.Context, deckIDs []int64) (map[int64]int, error) {
	b.toReviewIDs = append(b.toReviewIDs, deckIDs...)
	out := map[int64]int{}
	for _, id := range deckIDs {
		if n, ok := b.fx.toReview[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

func (b *scopeTestBridge) LoadDeckNewsBulk(_ context.Context, _ int64, deckIDs []int64, _ map[int64]struct{}) (map[int64]httpx.DeckNewsCounts, error) {
	b.newsIDs = append(b.newsIDs, deckIDs...)
	out := map[int64]httpx.DeckNewsCounts{}
	for _, id := range deckIDs {
		if n, ok := b.fx.news[id]; ok {
			out[id] = httpx.DeckNewsCounts{Added: n.Added, Modified: n.Modified, Remarks: n.Remarks, Replies: n.Replies}
		}
	}
	return out, nil
}

func (b *scopeTestBridge) ListVisibleDeckThreadsBulk(_ context.Context, _ int64, deckIDs []int64) (map[int64][]domain.DeckThreadLink, error) {
	b.attachedIDs = append(b.attachedIDs, deckIDs...)
	return map[int64][]domain.DeckThreadLink{}, nil
}

func (b *scopeTestBridge) LoadDeckPreviewsBulk(_ context.Context, deckIDs []int64) (map[int64]httpx.DeckPreview, error) {
	b.previewIDs = append(b.previewIDs, deckIDs...)
	return map[int64]httpx.DeckPreview{}, nil
}

func (b *scopeTestBridge) GetDeckBlocks(_ context.Context, _ domain.Actor, _, _ int64, _ bool) ([]httpx.BlockResponse, bool) {
	return nil, false
}

func (b *scopeTestBridge) DeckReadings(_ context.Context, inputs []domain.DeckReadingInput, _ map[int64]domain.Deck, _ time.Time) (map[int64]domain.DeckReading, error) {
	b.waitReads++
	out := map[int64]domain.DeckReading{}
	for _, in := range inputs {
		id := in.Deck.ID
		b.waitIDs = append(b.waitIDs, id)
		panels := b.fx.toReview[id]
		if b.waits != nil {
			panels = b.waits[id].Decisions
		}
		out[id] = domain.DeckReading{Wait: b.waits[id], Reader: scopeTestReader(in.Reader, panels)}
	}
	return out, nil
}

func (*scopeTestBridge) VersionsReadUnderADraft(context.Context, []domain.Deck) (map[int64]domain.Deck, error) {
	return nil, nil
}

func (*scopeTestBridge) DeckPreviewOf([]domain.Block) httpx.DeckPreview { return httpx.DeckPreview{} }
