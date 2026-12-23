package domain

import (
	"slices"
	"testing"
)

func TestActionTypeLists(t *testing.T) {
	t.Parallel()
	all := AllActionTypes()
	sorted := slices.Sorted(slices.Values(all))
	if len(slices.Compact(sorted)) != len(all) {
		t.Fatalf("duplicate action type in %v", all)
	}
	for _, human := range []string{ActionTypeSessionCompact, ActionTypeSessionPermission, ActionTypePermissionWait} {
		if slices.Contains(ConnectorActionTypes(), human) {
			t.Fatalf("%q waits for a human or the session: a connector must not claim it", human)
		}
		if !slices.Contains(all, human) {
			t.Fatalf("%q missing from the closed list", human)
		}
	}
}
