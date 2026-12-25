package ui

import (
	"testing"
	"time"

	uiports "odea/server/internal/ports/ui"
)

func TestForYouQuestionColors(t *testing.T) {
	repo, none, slot := "odea", "aucun", 3
	of := func(q uiports.UIPendingRequest) ForYouQuestionJSON { return ForYouQuestionOf(q, time.Time{}) }
	recorded := of(uiports.UIPendingRequest{AuthorRepo: &repo, ColorSlot: &slot, ColorHex: "#336699"})
	if recorded.ColorSlot == nil || *recorded.ColorSlot != 3 || recorded.ColorHex != "#336699" {
		t.Fatalf("recorded color not applied: %v %q", recorded.ColorSlot, recorded.ColorHex)
	}
	derived := of(uiports.UIPendingRequest{AuthorRepo: &repo})
	if derived.ColorSlot == nil || derived.ColorHex != "" {
		t.Fatalf("a repository without a recorded slot takes a derived one: %v %q", derived.ColorSlot, derived.ColorHex)
	}
	bare := of(uiports.UIPendingRequest{AuthorRepo: &none})
	hidden := of(uiports.UIPendingRequest{})
	if bare.ColorSlot != nil || hidden.ColorSlot != nil {
		t.Fatalf("a question without a visible repository takes no color")
	}
}
