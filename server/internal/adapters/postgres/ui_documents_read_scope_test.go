package postgres

import (
	"reflect"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

// The For you scope adds exactly the filters the judge always applies; the all scope adds none.
func TestDeckInboxScopeWhereParts(t *testing.T) {
	all, err := deckInboxScopeWhereParts(domain.DeckInboxScopeAll)
	if err != nil || len(all) != 0 {
		t.Fatalf("all scope: want no extra filter, got %q (err %v)", all, err)
	}

	forYou, err := deckInboxScopeWhereParts(domain.DeckInboxScopeForYou)
	if err != nil {
		t.Fatalf("for_you scope: %v", err)
	}
	want := []string{
		"d.archived_at IS NULL",
		"d.audience <> 'agents'",
		handedDeckSQL,
		"(COALESCE(NULLIF(d.state, ''), 'published') <> 'reviewed'" +
			" OR (dr.filed_at IS NULL AND dr.dismissed_at IS NOT NULL" +
			" AND d.answered_round IS DISTINCT FROM COALESCE(d.round, 1)))",
	}
	if !reflect.DeepEqual(forYou, want) {
		t.Fatalf("for_you scope filters:\nwant %q\ngot  %q", want, forYou)
	}
	for _, part := range forYou {
		// a filed deck can come back after a change: the scope must never drop it
		if strings.Contains(part, "dr.filed_at IS NOT NULL") {
			t.Fatalf("for_you scope must not filter filed decks: %q", part)
		}
	}
}

func TestDeckThreadsStateUsesAWindowOnlyOverEveryThread(t *testing.T) {
	if columns, window := deckThreadsStateSQL(false); window == "" || strings.Contains(columns, "SELECT") {
		t.Errorf("every thread: columns %q, window %q", columns, window)
	}
	if columns, window := deckThreadsStateSQL(true); window != "" || strings.Contains(columns, "OVER") {
		t.Errorf("one thread: columns %q, window %q", columns, window)
	}
}

func TestDeckInboxScopeRejectsUnknownScope(t *testing.T) {
	if _, err := deckInboxScopeWhereParts(domain.DeckInboxScope("bogus")); err == nil {
		t.Fatal("unknown scope: want an error, got none")
	}
}
