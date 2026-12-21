package connector

import (
	"testing"

	"odea/connector/internal/contract"
)

func TestReconnectedToolsOnlyOnTheWayBack(t *testing.T) {
	view := []ToolConnectionView{
		{Tool: "alpha", State: contract.Connected},
		{Tool: "beta", State: contract.Connected},
		{Tool: "gamma", State: contract.Disconnected},
		{Tool: "delta", State: contract.Connected},
	}
	before := map[string]string{
		"alpha": contract.Disconnected, // back: refresh
		"beta":  contract.Connected,    // nothing changed
		"gamma": contract.Connected,    // cut, not back
		// delta: first reading, not a way back
	}
	got := reconnectedTools(before, view)
	if len(got) != 1 || got[0] != "alpha" {
		t.Fatalf("reconnectedTools = %v, want [alpha]", got)
	}
	if st := connectionStates(view); st["gamma"] != contract.Disconnected || len(st) != 4 {
		t.Fatalf("connectionStates = %v", st)
	}
}
