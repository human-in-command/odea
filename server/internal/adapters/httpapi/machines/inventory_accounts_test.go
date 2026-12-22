package machines

import (
	"encoding/json"
	"testing"
)

// The accounts a connector declares under `tool_accounts` reach the machine
// inventory; a document stored before the English keys still reads.
func TestBuildInventoryAccountsReadsDeclaredToolAccounts(t *testing.T) {
	cases := map[string]string{
		"declared":      `{"tool_accounts": [{"provider": "anthropic", "label": "Max", "state": "detected", "stable_identifier": "id-1"}]}`,
		"stored legacy": `{"accounts": [{"provider": "anthropic", "label": "Max", "state": "detected", "stable_identifier": "id-1"}]}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			var inv map[string]json.RawMessage
			if err := json.Unmarshal([]byte(raw), &inv); err != nil {
				t.Fatal(err)
			}
			got := buildInventoryAccountsJSON(inv)
			if len(got) != 1 {
				t.Fatalf("got %d accounts, want 1: %+v", len(got), got)
			}
			if got[0].Provider != "anthropic" || got[0].Label == nil || *got[0].Label != "Max" {
				t.Fatalf("account read wrong: %+v", got[0])
			}
		})
	}
}

func TestBuildInventoryAccountsPrefersDeclaredNameAndSkipsMissing(t *testing.T) {
	inv := map[string]json.RawMessage{
		"tool_accounts": json.RawMessage(`[{"provider": "openai"}]`),
		"accounts":      json.RawMessage(`[{"provider": "anthropic"}, {"provider": "google"}]`),
	}
	if got := buildInventoryAccountsJSON(inv); len(got) != 1 || got[0].Provider != "openai" {
		t.Fatalf("declared tool_accounts must win: %+v", got)
	}
	if got := buildInventoryAccountsJSON(map[string]json.RawMessage{}); len(got) != 0 {
		t.Fatalf("no accounts declared must give none: %+v", got)
	}
}
