package postgres

import (
	"strings"
	"testing"
)

func TestForYouHistoryDecksBranchSQLReturnsRawFacts(t *testing.T) {
	for _, forbidden := range []string{
		"answered_round = CASE",
		"'answered'",
		"'expired'",
		"jsonb_array_length(b.choices)",
		"COUNT(*)",
	} {
		if strings.Contains(forYouHistoryDecksBranchSQL, forbidden) {
			t.Errorf("deck branch still decides the history with %q; leave it to domain", forbidden)
		}
	}
	for _, needed := range []string{
		"d.state AS raw_outcome",
		"'answered_round', d.answered_round",
		"'read_answered_round', dr.answered_round",
		"'thread_state', t.state",
		"'filed', dr.filed_at IS NOT NULL",
	} {
		if !strings.Contains(forYouHistoryDecksBranchSQL, needed) {
			t.Errorf("deck branch misses raw fact %q", needed)
		}
	}
}
