package modellookup_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"odea/shared/apiv3"
	"odea/shared/modellookup"
)

type sharedFixture struct {
	Catalog apiv3.ModelCatalogResponse `json:"catalog"`
	Cases   []sharedCase               `json:"cases"`
}

type sharedCase struct {
	Name         string `json:"name"`
	Model        string `json:"model"`
	Tool         string `json:"tool"`
	Provider     string `json:"provider"`
	Window       int    `json:"window"`
	WindowSource string `json:"window_source"`
	Scope        string `json:"scope"`
}

func loadSharedFixture(t *testing.T) sharedFixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "model_lookup_cases.json"))
	if err != nil {
		t.Fatalf("read shared fixture: %v", err)
	}
	var fixture sharedFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("unmarshal shared fixture: %v", err)
	}
	if len(fixture.Cases) == 0 {
		t.Fatal("shared fixture contains no cases")
	}
	return fixture
}

func TestSharedModelLookupTable(t *testing.T) {
	t.Parallel()
	fixture := loadSharedFixture(t)

	modes := []struct {
		name              string
		dropCanonPrefixes bool
	}{
		{name: "with_canonical_prefixes", dropCanonPrefixes: false},
		{name: "legacy_server_without_canonical_prefixes", dropCanonPrefixes: true},
	}

	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			t.Parallel()
			catalog := fixture.Catalog
			if mode.dropCanonPrefixes {
				catalog.CanonicalPrefixes = nil
			}
			idx := modellookup.NewIndex(catalog)
			for _, tc := range fixture.Cases {
				t.Run(tc.Name, func(t *testing.T) {
					match, ok := idx.ContextWindow(tc.Model)
					gotWindow := 0
					gotSource := ""
					if ok {
						gotWindow = match.Window.Tokens
						gotSource = string(match.Source)
					}
					if gotWindow != tc.Window || gotSource != tc.WindowSource {
						t.Errorf("ContextWindow(%q) = (%d, %q), want (%d, %q)",
							tc.Model, gotWindow, gotSource, tc.Window, tc.WindowSource)
					}
					if gotScope := idx.QuotaScope(tc.Tool, tc.Model, tc.Provider); gotScope != tc.Scope {
						t.Errorf("QuotaScope(%q, %q, %q) = %q, want %q",
							tc.Tool, tc.Model, tc.Provider, gotScope, tc.Scope)
					}
				})
			}
		})
	}
}

func TestStripHelpersAndEdgeCases(t *testing.T) {
	t.Parallel()

	dateCases := map[string]string{
		"-20261201":      "-20261201",
		"model-2026120":  "model-2026120",
		"model-20261201": "model",
		"model-2026120a": "model-2026120a",
	}
	for input, want := range dateCases {
		if got := modellookup.StripDateSuffix(input); got != want {
			t.Errorf("StripDateSuffix(%q) = %q, want %q", input, got, want)
		}
	}

	effortCases := map[string]string{
		"-high":       "-high",
		"model-low":   "model",
		"model-xhigh": "model",
		"model-fast":  "model-fast",
	}
	for input, want := range effortCases {
		if got := modellookup.StripEffortSuffix(input); got != want {
			t.Errorf("StripEffortSuffix(%q) = %q, want %q", input, got, want)
		}
	}

	versionCases := map[string]string{
		"-v1":          "-v1",
		"model-v":      "model-v",
		"model-v1":     "model",
		"model-v12":    "model",
		"model-v1.1":   "model-v1.1",
		"flint-v1.1":   "flint-v1.1",
		"model-v1beta": "model-v1beta",
	}
	for input, want := range versionCases {
		if got := modellookup.StripVersionSuffix(input); got != want {
			t.Errorf("StripVersionSuffix(%q) = %q, want %q", input, got, want)
		}
	}

	colonCases := map[string]string{
		"account:plan/glm-5.3":      "account:plan/glm-5.3",
		"account:plan/glm-5.3:free": "account:plan/glm-5.3",
		"claude-opus-4-5-v1:0":      "claude-opus-4-5-v1",
		":free":                     ":free",
	}
	for input, want := range colonCases {
		if got := modellookup.StripColonSuffix(input); got != want {
			t.Errorf("StripColonSuffix(%q) = %q, want %q", input, got, want)
		}
	}

	for _, source := range modellookup.AllWindowSources() {
		if !source.Valid() {
			t.Errorf("WindowSource(%q).Valid() = false", source)
		}
	}
	if modellookup.WindowSource("guessed").Valid() {
		t.Error("WindowSource(guessed).Valid() = true")
	}
}

func TestExactModelTakesPriorityOverStrippedAndDashCanonicalPrefix(t *testing.T) {
	t.Parallel()

	idx := modellookup.NewIndex(apiv3.ModelCatalogResponse{
		Version:           "prio-v1",
		CanonicalPrefixes: []string{"glm-", "claude-"},
		WindowSuffixes: map[string]apiv3.CatalogContextWindow{
			"[1m]":  {Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
			"[1m]x": {Tokens: 1_500_000, Reliability: apiv3.CatalogReliabilityOfficial},
		},
		Providers: map[string]apiv3.CatalogProvider{
			"google": {DisplayName: "Google", DefaultScope: "gemini"},
		},
		Families: []apiv3.CatalogModelFamily{
			{
				ID:                "gemini-4",
				Prefix:            "gemini-4-",
				ExcludeSubstrings: []string{"legacy"},
				Provider:          "google",
				QuotaScopes:       map[string]string{"google": "gemini"},
				ContextWindow:     &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
			},
		},
		Models: map[string]apiv3.CatalogModel{
			"claude-opus-4-5-20251101": {
				Provider:      "anthropic",
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 200_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
			"claude-opus-4-5": {
				Provider:      "anthropic",
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 300_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
			"glm-5.3": {
				Provider:      "zai",
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityObserved},
			},
			"family-backed": {
				Provider: "google",
				Family:   "gemini-4",
			},
			"explicit-empty-scope": {
				Provider:    "google",
				QuotaScopes: map[string]string{"google": ""},
			},
		},
	})

	if match, ok := idx.ContextWindow("claude-opus-4-5-20251101"); !ok || match.Window.Tokens != 200_000 {
		t.Fatalf("exact dated model = (%+v, %v), want 200000", match, ok)
	}
	if match, ok := idx.ContextWindow("claude-opus-4-5-20251101-high"); !ok || match.Window.Tokens != 200_000 {
		t.Fatalf("dated model + effort = (%+v, %v), want 200000", match, ok)
	}
	if match, ok := idx.ContextWindow("claude-opus-4-5-20260101-high"); !ok || match.Window.Tokens != 300_000 {
		t.Fatalf("uncatalogued date + effort = (%+v, %v), want 300000", match, ok)
	}
	if match, ok := idx.ContextWindow("custom[1m]x"); !ok || match.Window.Tokens != 1_500_000 {
		t.Fatalf("longest window suffix = (%+v, %v), want 1500000", match, ok)
	}
	if match, ok := idx.ContextWindow("zai-glm-5.3-20260101-v1:0-high"); !ok || match.Window.Tokens != 1_000_000 {
		t.Fatalf("dash canonical prefix = (%+v, %v), want 1000000", match, ok)
	}
	if match, ok := idx.ContextWindow("family-backed"); !ok || match.Window.Tokens != 1_048_576 || match.Source != modellookup.WindowSourceFamily {
		t.Fatalf("family-backed model = (%+v, %v), want 1048576/family", match, ok)
	}
	if _, ok := idx.ContextWindow("gemini-4-preview-legacy-high"); ok {
		t.Fatal("excluded family substring must not match")
	}
	if scope, has := idx.DeclaredQuotaScope("explicit-empty-scope", "google"); !has || scope != "" {
		t.Fatalf("DeclaredQuotaScope(explicit-empty-scope) = (%q, %v), want (\"\", true)", scope, has)
	}
	if scope := idx.QuotaScope("gemini", "explicit-empty-scope", "google"); scope != "" {
		t.Fatalf("QuotaScope(explicit-empty-scope) = %q, want empty (not DefaultScope)", scope)
	}

	var nilIdx *modellookup.Index
	if _, ok := nilIdx.ContextWindow("claude-opus-4-5"); ok {
		t.Fatal("nil index must return false for ContextWindow")
	}
	if got := nilIdx.QuotaScope("gemini", "claude-opus-4-5", "google"); got != "" {
		t.Fatalf("nil index QuotaScope = %q, want empty", got)
	}
	if nilIdx.IsRetired("gemini", "claude-opus-4-5") {
		t.Fatal("nil index IsRetired must be false")
	}
}
