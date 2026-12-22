package connector

import (
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

type scopeTool struct{ contract.Tool }

func (scopeTool) HeldScopes() ([]string, []int)   { return []string{"odea-held-1"}, nil }
func (scopeTool) IsSharedService(a []string) bool { return len(a) == 1 && a[0] == "svc" }

func TestOwnerlessScopesDeclaration(t *testing.T) {
	var lines []string
	c := &Connector{Tools: []contract.Tool{scopeTool{}}, Journal: func(s string) { lines = append(lines, s) }}
	if c.ownerlessScopes() != nil {
		t.Fatal("without a listing the declaration says nothing")
	}
	state := apiv3.ScopesStateNotApplicable
	one := func(name string, argv ...string) machine.ScopeFacts {
		return machine.ScopeFacts{Name: name, Processes: []machine.ScopeProcess{{PID: 7, Name: "p", Argv: argv}}}
	}
	c.ScopeList = func() ([]machine.ScopeFacts, apiv3.ScopesState) {
		return []machine.ScopeFacts{one("odea-held-1"), one("odea-shared-2", "svc"), one("odea-left-3", "secret")}, state
	}
	if got := c.ownerlessScopes(); got.State != state || len(got.Items) != 0 {
		t.Fatalf("not applicable: %+v", got)
	}
	state = apiv3.ScopesStateOK
	got := c.ownerlessScopes()
	if len(got.Items) != 2 || got.Items[0].Name != "odea-left-3" || got.Items[1].Kind != apiv3.ScopeKindShared {
		t.Fatalf("items: %+v", got.Items)
	}
	c.journalLeftovers(got)
	c.journalLeftovers(got)
	if len(lines) != 1 || !strings.Contains(lines[0], "odea-left-3") || strings.Contains(lines[0], "secret") {
		t.Fatalf("journal: %v", lines)
	}
}
