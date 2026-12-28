package shared

import (
	"encoding/json"
	"slices"
	"testing"

	"odea/server/internal/domain"
)

func TestDeclaredModelStaysOfferedBesideAnotherProvider(t *testing.T) {
	const requesty = "requesty/google/gemma-4-31b-it"
	cases := []struct {
		name     string
		declared []string
	}{
		{"alone", []string{requesty}},
		{"beside a free variant", []string{"openrouter/google/gemma-4-31b-it:free", requesty}},
		{"beside another provider", []string{"kilo/google/gemma-4-31b-it", requesty}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reversed := slices.Clone(c.declared)
			slices.Reverse(reversed)
			for _, ids := range [][]string{c.declared, reversed} {
				caps, err := json.Marshal(map[string][]string{"models": ids})
				if err != nil {
					t.Fatal(err)
				}
				models := ResolveArbitrableModels([]domain.Installation{{Tool: "opencode", Capabilities: caps}})
				var got []string
				for _, m := range models {
					if m.Account == "requesty" {
						got = append(got, m.ID)
					}
				}
				if !slices.Equal(got, []string{requesty}) {
					t.Errorf("declared %q: requesty lines = %q, want %q", ids, got, requesty)
				}
			}
		})
	}
}
