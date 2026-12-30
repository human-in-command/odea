package postgres

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/reqcache"
)

func TestLoadedDeckRowsServeOnlyTheAskedDecks(t *testing.T) {
	t.Parallel()
	row := func(columns ...string) []json.RawMessage {
		out := make([]json.RawMessage, len(columns))
		for i, c := range columns {
			out[i] = json.RawMessage(c)
		}
		return out
	}
	facts := &reqcache.DeckInboxFacts{
		Loaded:  true,
		DeckIDs: map[int64]bool{1: true, 2: true},
		Sources: map[string][][]json.RawMessage{deckFactNews: {
			row(`1`, `{"a": 1}`, `"2026-12-30T12:00:00.5+00:00"`, `null`),
			row(`2`, `null`, `null`, `"two"`),
		}},
	}
	if _, ok := loadedDeckRows(facts, deckFactNews, 0, []int64{1, 3}); ok {
		t.Fatal("a deck that was not listed must be queried")
	}
	rows, ok := loadedDeckRows(facts, deckFactNews, 0, []int64{1})
	if !ok || !rows.Next() {
		t.Fatal("the listed deck has a row")
	}
	var (
		id      int64
		doc     []byte
		at      *time.Time
		subject *string
	)
	if err := rows.Scan(&id, &doc, &at, &subject); err != nil {
		t.Fatalf("scan: %v", err)
	}
	want := time.Date(2026, 12, 30, 12, 0, 0, 500_000_000, time.UTC).Local()
	if id != 1 || string(doc) != `{"a": 1}` || at == nil || *at != want || subject != nil {
		t.Fatalf("scanned %d, %s, %v, %v", id, doc, at, subject)
	}
	if rows.Next() {
		t.Fatal("the other deck must not be served")
	}
}
