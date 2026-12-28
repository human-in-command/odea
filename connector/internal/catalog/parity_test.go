package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"odea/shared/apiv3"
)

type sharedLookupFixture struct {
	Catalog apiv3.ModelCatalogResponse `json:"catalog"`
	Cases   []sharedLookupCase         `json:"cases"`
}

type sharedLookupCase struct {
	Name     string `json:"name"`
	Model    string `json:"model"`
	Tool     string `json:"tool"`
	Provider string `json:"provider"`
	Window   int    `json:"window"`
	Scope    string `json:"scope"`
}

func TestConnectorMatchesSharedModelLookupTable(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "shared", "modellookup", "testdata", "model_lookup_cases.json"))
	if err != nil {
		t.Fatalf("read shared lookup fixture: %v", err)
	}
	var fixture sharedLookupFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("unmarshal shared lookup fixture: %v", err)
	}
	if len(fixture.Cases) == 0 {
		t.Fatal("shared lookup fixture has no cases")
	}

	modes := []struct {
		name              string
		dropCanonPrefixes bool
	}{
		{name: "with_canonical_prefixes", dropCanonPrefixes: false},
		{name: "legacy_server_without_canonical_prefixes", dropCanonPrefixes: true},
	}

	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			resp := fixture.Catalog
			if mode.dropCanonPrefixes {
				resp.CanonicalPrefixes = nil
			}
			snap := NewSnapshot(resp)
			for _, tc := range fixture.Cases {
				t.Run(tc.Name, func(t *testing.T) {
					if got := snap.ContextWindow(tc.Model); got != tc.Window {
						t.Errorf("ContextWindow(%q) = %d, want %d", tc.Model, got, tc.Window)
					}
					if got := snap.QuotaScope(tc.Tool, tc.Model, tc.Provider); got != tc.Scope {
						t.Errorf("QuotaScope(%q, %q, %q) = %q, want %q",
							tc.Tool, tc.Model, tc.Provider, got, tc.Scope)
					}
				})
			}
		})
	}
}
