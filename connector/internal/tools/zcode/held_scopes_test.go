package zcode

import (
	"slices"
	"testing"
)

func TestHeldScopes(t *testing.T) {
	z, first, second, _ := scopeBench(t)
	second.Terminated = true
	names, _ := z.HeldScopes()
	for _, want := range []string{"odea-zcode-before", "odea-zcode-now"} {
		if !slices.Contains(names, want) {
			t.Fatalf("held = %v, missing %s", names, want)
		}
	}
	first.Terminated = true
	if names, _ := z.HeldScopes(); len(names) != 0 {
		t.Fatalf("no live conversation, held = %v", names)
	}
}
