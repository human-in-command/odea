package postgres

import (
	"strings"
	"testing"
)

func TestUsageWindowBundleQueryAggregatesBeforeSessionJoin(t *testing.T) {
	t.Parallel()

	query := usageWindowBundleQuery()
	start := strings.Index(query, "active_sessions AS MATERIALIZED (")
	if start == -1 {
		t.Fatalf("usageWindowBundleQuery missing active_sessions CTE")
	}
	rest := query[start:]
	end := strings.Index(rest, "SELECT 'session'::text")
	if end == -1 {
		t.Fatalf("usageWindowBundleQuery missing session branch after active_sessions CTE")
	}
	activeSessionsCTE := rest[:end]

	if strings.Contains(activeSessionsCTE, "GROUP BY os.") {
		t.Fatalf("active_sessions CTE must not group by session columns: %s", activeSessionsCTE)
	}
	for _, want := range []string{
		"FROM am_range am",
		"WHERE am.minute >= $2",
		"GROUP BY am.session_id",
		") agg ON agg.session_id = os.id",
		"COALESCE(agg.in_tok, 0)::bigint AS in_tok",
		"COALESCE(agg.cw_count, 0) > 0",
		"COALESCE(agg.req_count, 0) > 0",
		"WHERE (os.ended_at IS NULL AND os.started_at < $3) OR agg.session_id IS NOT NULL",
	} {
		if !strings.Contains(activeSessionsCTE, want) {
			t.Fatalf("active_sessions CTE missing %q", want)
		}
	}
}
