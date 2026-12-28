package domain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"odea/shared/apiv3"
	"odea/shared/modellookup"
)

type sharedLookupFixture struct {
	Catalog apiv3.ModelCatalogResponse `json:"catalog"`
	Cases   []sharedLookupCase         `json:"cases"`
}

type sharedLookupCase struct {
	Name         string `json:"name"`
	Model        string `json:"model"`
	Tool         string `json:"tool"`
	Provider     string `json:"provider"`
	Window       int    `json:"window"`
	WindowSource string `json:"window_source"`
	Scope        string `json:"scope"`
}

func loadSharedLookupFixture(t *testing.T) sharedLookupFixture {
	t.Helper()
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
	return fixture
}

func TestServerMatchesSharedModelLookupTable(t *testing.T) {
	t.Parallel()
	fixture := loadSharedLookupFixture(t)
	shipped := ShippedModelCatalog()
	projected := modellookup.NewIndex(shipped.ToAPIV3())

	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			win := shipped.ResolveContextWindow(tc.Model, nil, nil)
			gotWin := 0
			if win.Value != nil {
				gotWin = *win.Value
			}
			if gotWin != tc.Window || win.Source != tc.WindowSource {
				t.Errorf("server ResolveContextWindow(%q) = (%d, %q), want (%d, %q)",
					tc.Model, gotWin, win.Source, tc.Window, tc.WindowSource)
			}

			gotScope := shipped.RefusalScopeForModel(tc.Tool, tc.Model, tc.Provider)
			if gotScope != tc.Scope {
				t.Errorf("server RefusalScopeForModel(%q, %q, %q) = %q, want %q",
					tc.Tool, tc.Model, tc.Provider, gotScope, tc.Scope)
			}

			wantScopes := []string{""}
			if tc.Scope != "" {
				wantScopes = append(wantScopes, tc.Scope)
			}
			if gotScopes := shipped.ScopesForModel(tc.Tool, tc.Model, tc.Provider); !slices.Equal(gotScopes, wantScopes) {
				t.Errorf("server ScopesForModel(%q, %q, %q) = %v, want %v",
					tc.Tool, tc.Model, tc.Provider, gotScopes, wantScopes)
			}

			projMatch, projOK := projected.ContextWindow(tc.Model)
			projWin := 0
			projSource := ""
			if projOK {
				projWin = projMatch.Window.Tokens
				projSource = string(projMatch.Source)
			}
			if projWin != gotWin || projSource != win.Source {
				t.Errorf("projected ContextWindow(%q) = (%d, %q), server = (%d, %q)",
					tc.Model, projWin, projSource, gotWin, win.Source)
			}
			if projScope := projected.QuotaScope(tc.Tool, tc.Model, tc.Provider); projScope != gotScope {
				t.Errorf("projected QuotaScope(%q, %q, %q) = %q, server = %q",
					tc.Tool, tc.Model, tc.Provider, projScope, gotScope)
			}
		})
	}
}
