package postgres

import (
	"strings"
	"testing"
)

func TestForYouUnseenHandoffsQueryIsBounded(t *testing.T) {
	t.Parallel()
	if forYouUnseenHandoffsScanLimit <= forYouUnseenHandoffsMax {
		t.Fatalf("scan limit (%d) must exceed Go card cap (%d)",
			forYouUnseenHandoffsScanLimit, forYouUnseenHandoffsMax)
	}
	for _, want := range []string{
		"LIMIT $3",
		"h.done_at < $2",
		"s.ended_at IS NULL",
		"succ.ended_at IS NULL",
		"NOT EXISTS",
	} {
		if !strings.Contains(forYouUnseenHandoffsQuery, want) {
			t.Fatalf("forYouUnseenHandoffsQuery missing bound/pre-filter %q", want)
		}
	}
}
