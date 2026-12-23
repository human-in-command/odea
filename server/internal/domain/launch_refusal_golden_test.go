package domain

import (
	"encoding/json"
	"testing"
	"time"
)

// The bytes of each launch refusal's details, empty values included (#1790).
func TestGoldenLaunchRefusalDetails(t *testing.T) {
	reset := time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC)
	acc := ToolAccount{ID: 7, Provider: "anthropic", Label: "Anthropic Pro"}
	cases := map[string]struct {
		ref  *Refusal
		want string
	}{
		"exhausted with reset": {
			ExhaustedRefusal(acc, "claude-code", &QuotaWindow{WindowName: "week", ResetsAt: &reset}),
			`{"account_id":7,"label":"Anthropic Pro","provider":"anthropic","resets_at":"2026-01-01T14:00:00Z","tool":"claude-code","window":"week"}`,
		},
		"exhausted, empty values": {
			ExhaustedRefusal(ToolAccount{}, "", &QuotaWindow{}),
			`{"account_id":0,"label":"","provider":"","tool":"","window":""}`,
		},
		"starter": {
			StarterUnavailableRefusal("host", "claude-code"),
			`{"machine":"host","reason_code":"starter_unavailable","tool":"claude-code"}`,
		},
		"starter, empty values": {
			StarterUnavailableRefusal("", ""),
			`{"machine":"","reason_code":"starter_unavailable","tool":""}`,
		},
		"consent": {
			ConsentRequiredRefusal(ActorSession, "host", "claude-code"),
			`{"machine":"host","reason_code":"tool_consent_required","tool":"claude-code"}`,
		},
		"consent, empty values": {
			ConsentRequiredRefusal(ActorOperator, "", ""),
			`{"machine":"","reason_code":"tool_consent_required","tool":""}`,
		},
		"model not in catalog": {
			ModelNotInToolCatalogRefusal("host", "claude-code", "m", []string{"a", "b"}),
			`{"available_models":["a","b"]}`,
		},
		"model not in an empty catalog": {
			ModelNotInToolCatalogRefusal("", "", "", nil),
			``,
		},
	}
	for name, c := range cases {
		got := ""
		if details := c.ref.ToResponse().Details; details != nil {
			raw, err := json.Marshal(details)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			got = string(raw)
		}
		if got != c.want {
			t.Errorf("%s: details = %s, want %s", name, got, c.want)
		}
	}
}
