package domain

import "testing"

func TestLeastUsedSessionShadeHasNoDuplicateUpToThePaletteSize(t *testing.T) {
	t.Parallel()
	var used []int
	for i := 0; i < SessionShadePaletteSize; i++ {
		got := LeastUsedSessionShade(used)
		if got != i {
			t.Fatalf("shade %d = %d, used %v", i, got, used)
		}
		used = append(used, got)
	}
	if got := LeastUsedSessionShade(used); got != 0 {
		t.Fatalf("full palette = %d, want 0", got)
	}
	if got := LeastUsedSessionShade([]int{2, 0, -1, 12}); got != 1 {
		t.Fatalf("holes = %d, want 1", got)
	}
}
