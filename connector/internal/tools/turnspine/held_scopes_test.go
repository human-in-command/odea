package turnspine

import (
	"slices"
	"testing"
)

func TestHeldScopes(t *testing.T) {
	core := scopeCore(t, &fakeScopes{alive: []string{"odea-toolx-1", "odea-toolx-2"}})
	finishedTurn(core, "k1", "odea-toolx-1")
	gone := finishedTurn(core, "k2", "odea-toolx-2")
	gone.Terminated = true
	names, _ := core.HeldScopes()
	if !slices.Contains(names, "odea-toolx-1") || slices.Contains(names, "odea-toolx-2") {
		t.Fatalf("held = %v: a terminated conversation holds nothing", names)
	}
}
