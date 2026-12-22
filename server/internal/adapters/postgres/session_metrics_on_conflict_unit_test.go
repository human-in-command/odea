package postgres

import (
	"strings"
	"testing"
)

// TestBuildSessionMetricsOnConflictProvenanceFollowsContextMax guards the
// strict ground truth rule: when a new reading declares its own context_max,
// the stored provenance columns follow it instead of keeping the previous
// reading's source (a catalog-filled value must not survive a later
// tool-declared window, and vice versa).
func TestBuildSessionMetricsOnConflictProvenanceFollowsContextMax(t *testing.T) {
	sqlText := buildSessionMetricsOnConflict()
	for _, col := range []string{"context_max_source", "context_max_reliability", "context_max_note"} {
		want := "CASE WHEN EXCLUDED.context_max IS NOT NULL THEN EXCLUDED." + col + " ELSE session_metrics." + col + " END"
		if !strings.Contains(sqlText, want) {
			t.Fatalf("on-conflict clause for %s must follow the incoming context_max, want %q", col, want)
		}
		bad := "COALESCE(EXCLUDED." + col
		if strings.Contains(sqlText, bad) {
			t.Fatalf("on-conflict clause for %s must not keep the old provenance via COALESCE", col)
		}
	}
	// The single-row upsert builds its statement from the same on-conflict
	// clause; its insert part carries exactly 21 placeholders.
	single := buildSessionMetricsInsertValues() + buildSessionMetricsOnConflict()
	if !strings.Contains(single, "$21") || strings.Contains(single, "$22") {
		t.Fatalf("single-row upsert must bind exactly 21 placeholders, got %q", single)
	}
}
