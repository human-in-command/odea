package postgres

import (
	"reflect"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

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
			" AND (d.reviewed_at IS NULL OR dr.dismissed_at >= d.reviewed_at)" +
			" AND d.answered_round IS DISTINCT FROM COALESCE(d.round, 1)" +
			" AND t.state = 'open'))",
		"(COALESCE(d.nature, 'read') <> 'decide' OR COALESCE(NULLIF(d.state, ''), 'published') = 'draft' OR t.state = 'open')",
		"(dr.filed_at IS NULL" +
			" OR (COALESCE(NULLIF(d.state, ''), 'published') = 'ready' AND d.ready_at IS NOT NULL AND d.ready_at > dr.filed_at)" +
			" OR (COALESCE(NULLIF(d.state, ''), 'published') <> 'draft' AND " + deckHasPotentialNewsSQL + "))",
		"(COALESCE(d.nature, 'read') = 'decide'" +
			" OR COALESCE(NULLIF(d.state, ''), 'published') = 'draft'" +
			" OR dr.opened_at IS NULL" +
			" OR (d.ready_at IS NOT NULL AND dr.opened_at < d.ready_at)" +
			" OR " + deckHasPotentialNewsSQL +
			" OR " + deckHasBlockChoicesSQL + ")",
	}
	if !reflect.DeepEqual(forYou, want) {
		t.Fatalf("for_you scope filters:\nwant %q\ngot  %q", want, forYou)
	}
	for _, part := range forYou {
		// a filed deck can come back after a change or newer ready_at: never drop it unconditionally
		if part == "dr.filed_at IS NULL" || strings.Contains(part, "dr.filed_at IS NOT NULL") {
			t.Fatalf("for_you scope must keep filed decks that can come back: %q", part)
		}
	}
}

func TestDeckFactSourcesDropsDuplicatePreviewScan(t *testing.T) {
	sources := deckFactSources()
	for _, s := range sources {
		if s.name == "preview_blocks" {
			t.Fatalf("deckFactSources must not scan blocks a second time for preview_blocks")
		}
		if s.name == deckFactTurnBlocks && s.columns != deckTurnBlocksColumnCount {
			t.Fatalf("turn_blocks columns = %d, want %d", s.columns, deckTurnBlocksColumnCount)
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
