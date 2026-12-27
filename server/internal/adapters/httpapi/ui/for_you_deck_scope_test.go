package ui

import (
	"context"
	"reflect"
	"sort"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

var scopeTestNow = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

func scopeTestTime(d time.Duration) *time.Time {
	t := scopeTestNow.Add(d)
	return &t
}

// scopeTestRow is a deck as the query returns it, before the judge; mutate sets its state.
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

// scopeTestFixture covers each state the judge can meet, plus more rows than
// both For you caps, so the caps are reached.
func scopeTestFixture() scopeTestFixtureSet {
	fx := scopeTestFixtureSet{toReview: map[int64]int{}, news: map[int64]DeckNews{}}
	add := func(r httpx.DeckInboxQueryRow) { fx.rows = append(fx.rows, r) }
	opened := func(r *httpx.DeckInboxQueryRow) { r.OpenedAt = scopeTestTime(-time.Minute) }
	filed := func(r *httpx.DeckInboxQueryRow) {
		opened(r)
		r.FiledAt = scopeTestTime(-time.Minute)
	}

	add(scopeTestRow(1, "read", nil))    // new document
	add(scopeTestRow(2, "read", opened)) // open, nothing new
	add(scopeTestRow(3, "read", opened)) // modified document
	fx.news[3] = DeckNews{Added: 1}
	add(scopeTestRow(4, "read", filed)) // filed, untouched
	add(scopeTestRow(5, "read", filed)) // filed, then changed
	fx.news[5] = DeckNews{Modified: 1}
	add(scopeTestRow(6, "read", func(r *httpx.DeckInboxQueryRow) { r.ArchivedAt = scopeTestTime(-time.Hour) }))
	add(scopeTestRow(7, "read", func(r *httpx.DeckInboxQueryRow) { r.Audience = "agents" }))
	add(scopeTestRow(8, "read", func(r *httpx.DeckInboxQueryRow) { r.DeckState = "reviewed" }))
	add(scopeTestRow(9, "read", func(r *httpx.DeckInboxQueryRow) {
		opened(r)
		r.ThreadState = "closed"
		r.ThreadClosedAt = scopeTestTime(-30 * 24 * time.Hour)
	})) // filed automatically once its thread closed long ago
	add(scopeTestRow(10, "decide", opened)) // decision deck, nothing to review
	add(scopeTestRow(11, "decide", opened)) // decision deck to review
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
	add(scopeTestRow(14, "decide", filed)) // filed decision deck
	fx.toReview[14] = 1
	add(scopeTestRow(15, "decide", func(r *httpx.DeckInboxQueryRow) {
		opened(r)
		r.Audience = "agents"
	}))
	fx.toReview[15] = 1
	add(scopeTestRow(16, "read", nil)) // a read deck: to-review never applies
	fx.toReview[16] = 1
	for i := int64(0); i < 25; i++ {
		add(scopeTestRow(100+i, "read", nil)) // more new documents than the document cap
	}
	for i := int64(0); i < 55; i++ {
		id := 200 + i // more decision decks than the deck cap
		add(scopeTestRow(id, "decide", opened))
		fx.toReview[id] = 1
	}
	return fx
}

// scopeTestKeeps mirrors the for_you SQL filter on the fields it reads.
func scopeTestKeeps(r httpx.DeckInboxQueryRow) bool {
	return r.ArchivedAt == nil && r.Audience != "agents" && r.DeckState != "reviewed"
}

func scopeTestSelect(rows []httpx.DeckInboxQueryRow, toReview map[int64]int, news map[int64]DeckNews) (docs, decks []int64) {
	deckRows := make([]DeckInboxRow, 0, len(rows))
	for _, r := range rows {
		deckRows = append(deckRows, deckInboxRowFromPort(r))
	}
	items := assembleDeckInboxItems(deckRows, toReview, news, map[int64][]domain.DeckThreadLink{}, scopeTestNow)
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

// The scope only removes rows the judge already drops: the For you result is the same.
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

// Every row the scope drops is one the judge never selects, and a filed deck is kept by the scope.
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

// A filed deck that changed comes back For you; the same deck unchanged stays out.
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

// The For you read asks the store for the scope and queries news and counters only for the decks it keeps.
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

// A deck that waits for the human is a decision, with or without a question, and stays one
// with every choice set until its answer is sent, unless its threads are closed. A document to read never is. The turns
// are read at once, for all the decks.
func TestForYouListsEveryWaitingDeckAsADeck(t *testing.T) {
	question := "Which layout?"
	ready := func(r *httpx.DeckInboxQueryRow) {
		r.DeckState = "ready"
		r.ReadyAt = scopeTestTime(-time.Hour)
	}
	bridge := &scopeTestBridge{
		fx: scopeTestFixtureSet{
			rows: []httpx.DeckInboxQueryRow{
				scopeTestRow(1, "decide", ready), // no question, choices to make
				scopeTestRow(2, "decide", ready), // every choice set, nothing sent
				scopeTestRow(3, "decide", func(r *httpx.DeckInboxQueryRow) { r.DeckState = "reviewed" }), // sent
				scopeTestRow(4, "read", ready), // document to read
				scopeTestRow(5, "read", func(r *httpx.DeckInboxQueryRow) {
					ready(r)
					r.Question = &question
				}),
				scopeTestRow(6, "decide", func(r *httpx.DeckInboxQueryRow) { // every thread closed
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

// The Documents screen keeps every row: its scope is all.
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
}

func (b *scopeTestBridge) ListHumanSelfAgentIDs(_ context.Context, _ int64) (map[int64]struct{}, error) {
	return map[int64]struct{}{}, nil
}

func (b *scopeTestBridge) ListDeckInboxRows(_ context.Context, _ int64, _ *int64, _ []int64, scope domain.DeckInboxScope) ([]httpx.DeckInboxQueryRow, error) {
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
