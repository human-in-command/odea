package postgres

import (
	"strings"
	"testing"
)

// Guards the strict ground truth rule: a catalog-filled context_max must not survive a later tool-declared one, and vice versa.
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
	if !strings.Contains(sqlText, "context_used_min = CASE") || !strings.Contains(sqlText, "LEAST(COALESCE(session_metrics.context_used_min, EXCLUDED.context_used_min), EXCLUDED.context_used_min)") {
		t.Fatalf("on-conflict clause must keep the minimum valid context_used_min, got %q", sqlText)
	}
	// The single-row upsert shares this on-conflict clause; its insert part must carry exactly 22 placeholders.
	single := buildSessionMetricsInsertValues() + buildSessionMetricsOnConflict()
	if !strings.Contains(single, "$22") || strings.Contains(single, "$23") {
		t.Fatalf("single-row upsert must bind exactly 22 placeholders, got %q", single)
	}
}
