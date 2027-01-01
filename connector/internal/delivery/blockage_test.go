package delivery

import (
	"strings"
	"testing"
)

func TestBoundBlockage(t *testing.T) {
	if got := boundBlockage("  hors\n dépôt  "); got != "hors dépôt" {
		t.Fatalf("%q", got)
	}
	if got := boundBlockage(strings.Repeat("é", 500)); len([]rune(got)) != maxBlockage {
		t.Fatalf("%d runes", len([]rune(got)))
	}
	if got := boundBlockage(""); got != "" {
		t.Fatalf("%q", got)
	}
}
