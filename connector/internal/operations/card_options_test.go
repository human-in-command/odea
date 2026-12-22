package operations

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestCardOptionsShowConfidenceAndStakes(t *testing.T) {
	t.Parallel()
	reco := 0
	got := strings.Join(CardOptions([]string{"yes", "no"}, &reco, []int{90, 10}, apiv3.CardStakesNone), "\n")
	want := "  1. yes (recommended) · confidence 90\n  2. no · confidence 10\n  stakes: none"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := strings.Join(CardOptions([]string{"yes"}, nil, nil, ""), "\n"); got != "  1. yes" {
		t.Errorf("a card without the fields is unchanged: %q", got)
	}
}
