package domain

import (
	"strings"
	"testing"
)

func TestPendingRequestExcerpt(t *testing.T) {
	summary := "  Short   summary\nwith\tnewlines  "
	if got := PendingRequestExcerpt(&summary, "Longer content body"); got != "Short summary with newlines" {
		t.Fatalf("got %q, want %q", got, "Short summary with newlines")
	}

	blank := "   \n\t  "
	if got := PendingRequestExcerpt(&blank, "Fallback   content\nline"); got != "Fallback content line" {
		t.Fatalf("got %q, want %q", got, "Fallback content line")
	}

	long := strings.Repeat("a", PendingRequestExcerptMaxRunes+25)
	got := PendingRequestExcerpt(nil, long)
	if len([]rune(got)) != PendingRequestExcerptMaxRunes {
		t.Fatalf("rune length = %d, want %d", len([]rune(got)), PendingRequestExcerptMaxRunes)
	}
	if !strings.HasSuffix(got, "...") {
		t.Fatalf("expected ellipsis suffix, got %q", got)
	}

	if got := PendingRequestExcerpt(nil, "   "); got != "" {
		t.Fatalf("got %q, want empty string", got)
	}
}
