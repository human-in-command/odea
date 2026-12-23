package domain

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestNormalizeMachineScopes(t *testing.T) {
	if NormalizeMachineScopes(nil) != nil || NormalizeMachineScopes(&apiv3.MachineScopes{State: "maybe"}) != nil {
		t.Fatal("nothing declared, or an unknown state, must store nothing")
	}
	bad, negative := "yesterday", int64(-1)
	in := &apiv3.MachineScopes{State: apiv3.ScopesStateOK, Items: []apiv3.OwnerlessScope{
		{Name: "odea-a-1", Kind: apiv3.ScopeKindLeftover, Processes: 2, MainProcess: "node\n" + strings.Repeat("x", 100), StartedAt: &bad, MemoryBytes: &negative},
		{Name: "odea-a; rm -rf", Kind: apiv3.ScopeKindLeftover, Processes: 1},
		{Name: "--all", Kind: apiv3.ScopeKindShared, Processes: 1},
		{Name: "odea-b-1", Kind: "other", Processes: 1},
		{Name: "odea-c-1", Kind: apiv3.ScopeKindShared},
	}}
	got := NormalizeMachineScopes(in)
	if len(got.Items) != 1 || got.Items[0].Name != "odea-a-1" {
		t.Fatalf("items = %+v", got.Items)
	}
	item := got.Items[0]
	if len(item.MainProcess) != maxProcessNameLength || strings.Contains(item.MainProcess, "\n") ||
		item.StartedAt != nil || item.MemoryBytes != nil {
		t.Fatalf("item = %+v", item)
	}
	none := NormalizeMachineScopes(&apiv3.MachineScopes{State: apiv3.ScopesStateNotApplicable, Items: in.Items})
	if none.State != apiv3.ScopesStateNotApplicable || len(none.Items) != 0 {
		t.Fatalf("not applicable = %+v", none)
	}
}
