package postgres

import (
	"strings"
	"testing"
)

func TestForYouHistoryDecksBranchSQLCountsDecisionBlocksOnly(t *testing.T) {
	// Both int3 (total) and int4 (decided) must restrict to root decision blocks
	// (matching domain.BlockAsksDecision criteria: non-empty choices, never read-only panels).
	totalIdx := strings.Index(forYouHistoryDecksBranchSQL, ") AS int3,")
	decidedIdx := strings.Index(forYouHistoryDecksBranchSQL, ") AS int4,")
	if totalIdx < 0 || decidedIdx <= totalIdx {
		t.Fatalf("missing int3/int4 subqueries in forYouHistoryDecksBranchSQL")
	}
	int3SQL := forYouHistoryDecksBranchSQL[:totalIdx]
	int4SQL := forYouHistoryDecksBranchSQL[totalIdx:decidedIdx]

	required := []string{
		"b.archived_at IS NULL",
		"b.panel_id IS NULL",
		"b.type <> 'section'",
		"jsonb_array_length(b.choices) > 0",
		"b.choices IS NULL AND d.nature = 'decide'",
	}
	for _, needle := range required {
		if !strings.Contains(int3SQL, needle) {
			t.Errorf("int3 (deck_blocks_total) subquery missing %q", needle)
		}
		if !strings.Contains(int4SQL, needle) {
			t.Errorf("int4 (deck_blocks_decided) subquery missing %q", needle)
		}
	}
	if !strings.Contains(int4SQL, "lower(btrim(b.status)) NOT IN ('', 'to_review', 'a_voir')") {
		t.Errorf("int4 (deck_blocks_decided) subquery missing decided status predicate")
	}
}
