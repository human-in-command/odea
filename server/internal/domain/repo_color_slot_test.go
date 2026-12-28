package domain

import "testing"

func TestLeastUsedRepoColorSlot(t *testing.T) {
	tests := []struct {
		name      string
		usedSlots []int
		want      int
	}{
		{name: "no slots yet gives the first tint", usedSlots: nil, want: 0},
		{name: "ties go to the lowest slot", usedSlots: []int{0, 1, 13}, want: 2},
		{name: "least used wins", usedSlots: []int{0, 1, 0, 2, 1}, want: 3},
		{name: "slots wrap modulo the palette", usedSlots: []int{20, 40}, want: 1},
		{name: "negative slots are ignored", usedSlots: []int{-1, 0}, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LeastUsedRepoColorSlot(tt.usedSlots); got != tt.want {
				t.Fatalf("LeastUsedRepoColorSlot(%v) = %d, want %d", tt.usedSlots, got, tt.want)
			}
		})
	}
}

func TestRepoColorSlotFromKey(t *testing.T) {
	if got := RepoColorSlotFromKey("odea"); got < 0 || got >= RepoColorPaletteSize {
		t.Fatalf("derived slot of odea = %d, out of palette", got)
	}
	first, second := RepoColorSlotFromKey("odea"), RepoColorSlotFromKey("odea")
	if first != second {
		t.Fatal("derived slot of a key is not stable")
	}
	distinct := 0
	seen := map[int]bool{}
	for _, key := range []string{"odea", "alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta", "iota", "kappa", "lambda", "mu", "nu"} {
		slot := RepoColorSlotFromKey(key)
		if !seen[slot] {
			seen[slot] = true
			distinct++
		}
	}
	if distinct < RepoColorPaletteSize/2 {
		t.Fatalf("only %d distinct slots for 14 keys", distinct)
	}
}

func TestProjectColorAnswersTheSameForEveryFormOfAName(t *testing.T) {
	t.Parallel()
	slots := map[string]int{"odea": 5, "custom/full": 9}
	colors := map[string]string{"odea": "#112233"}

	if slot, hex := ProjectColor("org/Odea", slots, colors); slot != 5 || hex != "#112233" {
		t.Fatalf("ProjectColor(org/Odea) = (%d, %q), want (5, #112233)", slot, hex)
	}
	if slot, hex := ProjectColor("custom/full", slots, colors); slot != 9 || hex != "" {
		t.Fatalf("ProjectColor(custom/full) = (%d, %q), want (9, \"\")", slot, hex)
	}
	full, _ := ProjectColor("org/Alpha", nil, nil)
	short, _ := ProjectColor("alpha", nil, nil)
	if full != short || full != RepoColorSlotFromKey("alpha") {
		t.Fatalf("unregistered = %d / %d, want %d", full, short, RepoColorSlotFromKey("alpha"))
	}
}

func TestFillProjectColorsSkipsNamesThatAreNoProject(t *testing.T) {
	t.Parallel()
	slots, colors := map[string]int{"odea": 3}, map[string]string{"odea": "#112233"}
	FillProjectColors(slots, colors, "org/odea", "", "aucun")
	if len(slots) != 2 || slots["org/odea"] != 3 || colors["org/odea"] != "#112233" {
		t.Fatalf("slots = %v, colors = %v", slots, colors)
	}
}
