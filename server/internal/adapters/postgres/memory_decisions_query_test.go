package postgres

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"odea/server/db/migrations"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

// PostgreSQL uses a partial expression index only when the statement writes the
// same expression under the same conditions.
func TestMemoryDecisionsQueryWritesTheIndexedExpression(t *testing.T) {
	t.Parallel()
	raw, err := fs.ReadFile(migrations.FS, "000086_answered_card_search.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	flat := func(s string) string { return strings.Join(strings.Fields(strings.ReplaceAll(s, "m.", "")), " ") }
	migration := flat(string(raw))
	query, args := memoryDecisionsQuery(memoryports.DecisionFilter{
		ViewerUserID: 1, ThreadID: 7, Limit: 5,
		Terms: []domain.MemorySearchTerm{{Words: []string{"store"}}},
	})
	got := flat(query)
	for _, part := range []string{
		"to_tsvector('agora_search', answered_card_search_text(content, answer_text, options, answer_options))",
		"kind = 'request' AND answered_at IS NOT NULL AND withdrawn_at IS NULL",
		"deleted_at IS NULL AND archived_at IS NULL",
	} {
		if !strings.Contains(migration, part) || !strings.Contains(got, part) {
			t.Errorf("migration and query must both write %q:\n%s", part, got)
		}
	}
	// One argument for the word, read by both branches, before the thread filter.
	if strings.Count(query, "$3::text") != 2 || !strings.Contains(query, "c.thread_id = $4") || len(args) != 5 {
		t.Errorf("unexpected arguments %v in:\n%s", args, query)
	}
	if plain, plainArgs := memoryDecisionsQuery(memoryports.DecisionFilter{ViewerUserID: 1, Limit: 5}); strings.Contains(plain, "to_tsvector") ||
		strings.Contains(plain, "_match}") || len(plainArgs) != 3 {
		t.Errorf("a search without a word must match no text, got %v:\n%s", plainArgs, plain)
	}
}

func TestDecodeChosenOptionsIgnoresWhatItCannotRead(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string][]int{
		"":                             nil,
		"null":                         nil,
		"{}":                           nil,
		`"0"`:                          nil,
		"[1,0]":                        {1, 0},
		"[-1,9]":                       {-1, 9},
		`["x",1.5,99999999999,null,7]`: {7},
	} {
		if got := decodeChosenOptions([]byte(raw)); !slices.Equal(got, want) {
			t.Errorf("chosen options of %q = %v, want %v", raw, got, want)
		}
	}
}
