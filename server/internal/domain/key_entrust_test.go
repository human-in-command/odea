package domain

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestKeyEntrustStopsNamesOnlyToolsOfTheMachinesConcerned(t *testing.T) {
	const tabled = `{"accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"tool_managed"}]}`
	const injects = `{"accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"per_process_env"}]}`
	external := managedAccount("")
	external.CredentialCustody = CredentialCustodyExternalTool
	unbound := func(name, caps string) Installation {
		return Installation{Tool: name, Capabilities: []byte(caps)}
	}
	bound := linkedInstallation(tabled)
	bound.Tool = "delta"
	declared := map[string]json.RawMessage{"devbox": nil, "excluded": nil}
	machines := []MachineSnapshot{
		{Name: "devbox", Installations: []Installation{unbound("Zeta", tabled), unbound("alpha", injects)}},
		{Name: "laptop", Installations: []Installation{unbound("alpha", tabled)}},
		{Name: "excluded", Installations: []Installation{unbound("gamma", tabled)}, Choices: []InventoryChoice{
			{Key: "7", Kind: string(ChoiceKindToolAccount), State: "excluded"},
		}},
		{Name: "bound", Installations: []Installation{bound}},
	}

	if got := KeyEntrustStops(external, declared, machines); !slices.Equal(got, []string{"delta", "zeta"}) {
		t.Fatalf("stops = %v, want [delta zeta]: a machine without the subscription, or excluded, names nothing", got)
	}
	if got := KeyEntrustStops(managedAccount(CredentialStateValid), declared, machines); got != nil {
		t.Fatalf("a key Odea already holds stops nothing, got %v", got)
	}
}
