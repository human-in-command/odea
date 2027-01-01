package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestNormalizeLingerState(t *testing.T) {
	t.Parallel()
	for _, want := range apiv3.AllLingerStates() {
		if got := NormalizeLingerState(want); got != want {
			t.Fatalf("NormalizeLingerState(%q) = %q, want %q", want, got, want)
		}
	}
	for _, bad := range []apiv3.LingerState{"", "maybe", "yes", "ACTIVE"} {
		if got := NormalizeLingerState(bad); got != "" {
			t.Fatalf("NormalizeLingerState(%q) = %q, want empty", bad, got)
		}
	}
}
