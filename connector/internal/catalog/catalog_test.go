package catalog

import (
	"testing"

	"odea/shared/apiv3"
)

func sampleCatalogResponse() apiv3.ModelCatalogResponse {
	return apiv3.ModelCatalogResponse{
		Version: "cat-v1",
		WindowSuffixes: map[string]apiv3.CatalogContextWindow{
			"[1m]":  {Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
			"[2m]":  {Tokens: 2_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
			"[1m]x": {Tokens: 1_500_000, Reliability: apiv3.CatalogReliabilityOfficial},
		},
		Tools: map[string]apiv3.CatalogTool{
			"claude-code": {
				DisplayName:    "Claude Code",
				Aliases:        []string{"claude"},
				FallbackModels: []string{"claude-opus-5-5", "claude-opus-4-5-20251101"},
			},
			"gemini": {
				DisplayName:    "Gemini",
				Aliases:        []string{"gemini-cli"},
				FallbackModels: []string{"gemini-4-neon-medium", "gemini-4-argon-high"},
				DefaultModel:   "gemini-4-neon-medium",
			},
		},
		Families: []apiv3.CatalogModelFamily{
			{
				ID:                "gemini-4",
				Prefix:            "gemini-4-",
				ExcludeSubstrings: []string{"legacy"},
				ContextWindow:     &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
			},
			{
				ID:            "claude-opus-5",
				Prefix:        "claude-opus-5",
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
		},
		Models: map[string]apiv3.CatalogModel{
			"claude-opus-5-5": {
				DisplayName:   "Opus 5.5",
				Aliases:       []string{"claude-opus-5.5", "opus-5.5"},
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
			"claude-opus-4-5-20251101": {
				DisplayName:   "Opus 4.5",
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 200_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
			"claude-opus-4-5": {
				DisplayName:   "Opus 4.5 Base",
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 300_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
			"gemini-4-neon": {
				DisplayName:   "Gemini 4 Neon",
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
			},
			"gemini-4-argon": {
				DisplayName:    "Gemini 4 Argon",
				Aliases:        []string{"argon-4"},
				RetiredInTools: []string{"gemini"},
				ContextWindow:  &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
			},
			"family-backed-model": {
				Family: "claude-opus-5",
			},
		},
	}
}

func TestSnapshotContextWindowResolution(t *testing.T) {
	snap := NewSnapshot(sampleCatalogResponse())

	cases := []struct {
		model string
		want  int
	}{
		// window_suffixes
		{"claude-opus-4-5-20251101[1m]", 1_000_000},
		{"anthropic/claude-opus-4-5-20251101[1M]", 1_000_000},
		{"custom-model[2m]", 2_000_000},
		// Exact model takes priority over stripped date suffix
		{"claude-opus-4-5-20251101", 200_000},
		// Uncatalogued dated model strips date suffix to match base model
		{"claude-opus-4-5-20260101", 300_000},
		// Alias match & provider prefix strip
		{"claude-opus-5.5", 1_000_000},
		{"anthropic/opus-5.5", 1_000_000},
		// Closed effort suffix stripping (all 5 levels)
		{"gemini-4-neon-low", 1_048_576},
		{"gemini-4-neon-medium", 1_048_576},
		{"gemini-4-neon-high", 1_048_576},
		{"gemini-4-neon-xhigh", 1_048_576},
		{"gemini-4-neon-max", 1_048_576},
		// Model linked to family without explicit ContextWindow
		{"family-backed-model", 1_000_000},
		// Family prefix match + exclude_substrings
		{"gemini-4-preview", 1_048_576},
		{"gemini-4-preview-legacy", 0},
		{"claude-opus-5-9-high", 1_000_000},
		// Unknown / empty
		{"unknown-model", 0},
		{"", 0},
	}
	for _, tc := range cases {
		if got := snap.ContextWindow(tc.model); got != tc.want {
			t.Errorf("ContextWindow(%q) = %d, want %d", tc.model, got, tc.want)
		}
	}

	var nilSnap *Snapshot
	if got := nilSnap.ContextWindow("claude-opus-5-5"); got != 0 {
		t.Fatalf("nil Snapshot ContextWindow = %d, want 0", got)
	}
}

func TestSnapshotIsRetiredAndFallbacks(t *testing.T) {
	snap := NewSnapshot(sampleCatalogResponse())

	// Exact, alias, and effort-stripped retired check scoped per tool.
	if !snap.IsRetired("gemini", "gemini-4-argon") {
		t.Fatal("expected gemini-4-argon retired in gemini")
	}
	if !snap.IsRetired("gemini-cli", "gemini-4-argon-high") {
		t.Fatal("expected effort-suffixed gemini-4-argon-high retired via tool alias")
	}
	if !snap.IsRetired("gemini", "argon-4-medium") {
		t.Fatal("expected alias+effort argon-4-medium retired in gemini")
	}
	if snap.IsRetired("claude-code", "gemini-4-argon") {
		t.Fatal("gemini-4-argon must not be retired in claude-code")
	}

	// FallbackModels excludes retired models and enriches DisplayName + Window + Default.
	gemFB := snap.FallbackModels("gemini")
	if len(gemFB) != 1 || gemFB[0].ID != "gemini-4-neon-medium" || !gemFB[0].Default || gemFB[0].Window != 1_048_576 || gemFB[0].Label != "Gemini 4 Neon" {
		t.Fatalf("gemini fallback = %+v", gemFB)
	}

	claudeFB := snap.FallbackModels("claude")
	if len(claudeFB) != 2 || claudeFB[0].ID != "claude-opus-5-5" || claudeFB[0].Window != 1_000_000 || claudeFB[0].Default ||
		claudeFB[1].ID != "claude-opus-4-5-20251101" || claudeFB[1].Window != 200_000 {
		t.Fatalf("claude fallback = %+v", claudeFB)
	}

	var nilSnap *Snapshot
	if nilSnap.IsRetired("gemini", "gemini-4-argon") || nilSnap.FallbackModels("gemini") != nil {
		t.Fatal("nil Snapshot must return false and nil")
	}
}

func TestSnapshotQuotaScope(t *testing.T) {
	resp := sampleCatalogResponse()
	resp.Providers = map[string]apiv3.CatalogProvider{
		"google": {DisplayName: "Google", DefaultScope: "gemini"},
	}
	resp.Models["claude-opus-4-6"] = apiv3.CatalogModel{
		Provider:    "anthropic",
		QuotaScopes: map[string]string{"google": "claude-gpt"},
	}
	resp.Models["gemini-4-hydrogen-medium"] = apiv3.CatalogModel{
		Provider:    "google",
		QuotaScopes: map[string]string{"google": "gemini"},
	}
	snap := NewSnapshot(resp)

	if got := snap.QuotaScope("gemini", "claude-opus-4-6", "google"); got != "claude-gpt" {
		t.Fatalf("QuotaScope(claude-opus-4-6) = %q, want claude-gpt", got)
	}
	if got := snap.QuotaScope("gemini", "gemini-4-hydrogen-medium", "google"); got != "gemini" {
		t.Fatalf("QuotaScope(gemini-4-hydrogen-medium) = %q, want gemini", got)
	}
	if got := snap.QuotaScope("gemini", "", "google"); got != "gemini" {
		t.Fatalf("QuotaScope(empty) = %q, want gemini (DefaultScope)", got)
	}
	var nilSnap *Snapshot
	if got := nilSnap.QuotaScope("gemini", "claude-opus-4-6", "google"); got != "" {
		t.Fatalf("nil Snapshot QuotaScope = %q, want empty", got)
	}
}
