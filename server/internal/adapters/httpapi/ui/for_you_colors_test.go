package ui

import "testing"

func TestForYouQuestionsTakeTheColorOfTheirRepository(t *testing.T) {
	repo, other, none := "atelier", "carnet", "aucun"
	recorded := &ForYouQuestionJSON{AuthorRepo: &repo}
	derived := &ForYouQuestionJSON{AuthorRepo: &other}
	bare := &ForYouQuestionJSON{AuthorRepo: &none}
	hidden := &ForYouQuestionJSON{}

	applyRepoColors(map[string]int{repo: 3}, map[string]string{repo: "#336699"}, recorded, derived, bare, hidden)

	if recorded.ColorSlot == nil || *recorded.ColorSlot != 3 || recorded.ColorHex != "#336699" {
		t.Fatalf("recorded color not applied: %v %q", recorded.ColorSlot, recorded.ColorHex)
	}
	if derived.ColorSlot == nil || derived.ColorHex != "" {
		t.Fatalf("a repository without a recorded slot takes a derived one: %v %q", derived.ColorSlot, derived.ColorHex)
	}
	if bare.ColorSlot != nil || hidden.ColorSlot != nil {
		t.Fatal("no visible repository, no color")
	}
}
