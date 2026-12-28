package domain

import (
	"slices"
	"testing"
	"testing/fstest"
)

func intPtrCW(v int) *int { return &v }

func TestResolveContextWindowCatalogAndPrecedence(t *testing.T) {
	t.Parallel()

	declaredGemini := []DeclaredModelWindow{
		{ID: "gemini-4-neon-medium", Window: 1_048_576},
		{ID: "account:plan/GLM-5.3", Window: 1_000_000},
	}

	t.Run("explicit context_max wins over all other sources", func(t *testing.T) {
		win := ResolveContextWindow("gemini-4-neon-medium", intPtrCW(500_000), declaredGemini)
		if win.Value == nil || *win.Value != 500_000 {
			t.Fatalf("expected 500000, got %+v", win)
		}
		if win.Source != "adapter" || win.Reliability != "observed" {
			t.Fatalf("expected adapter/observed, got %+v", win)
		}
	})

	t.Run("host-declared installation window resolves gemini-4-neon-medium", func(t *testing.T) {
		win := ResolveContextWindow("gemini-4-neon-medium", nil, declaredGemini)
		if win.Value == nil || *win.Value != 1_048_576 {
			t.Fatalf("expected 1048576, got %+v", win)
		}
		if win.Source != "connector" || win.Reliability != "" {
			t.Fatalf("expected connector/empty reliability, got %+v", win)
		}
	})

	t.Run("host-declared bidirectional provider prefix match", func(t *testing.T) {
		win := ResolveContextWindow("GLM-5.3", nil, declaredGemini)
		if win.Value == nil || *win.Value != 1_000_000 || win.Source != "connector" {
			t.Fatalf("expected 1000000/connector, got %+v", win)
		}
	})

	t.Run("gemini-4-neon-medium catalog model match without host declaration", func(t *testing.T) {
		win := ResolveContextWindow("gemini-4-neon-medium", nil, nil)
		if win.Value == nil || *win.Value != 1_048_576 {
			t.Fatalf("expected 1048576, got %+v", win)
		}
		if win.Source != "catalogue" || win.Reliability != "observed" {
			t.Fatalf("expected catalogue/observed, got %+v", win)
		}
	})

	t.Run("uncatalogued gemini-4 model falls back to family without host declaration", func(t *testing.T) {
		win := ResolveContextWindow("gemini-4-future-medium", nil, nil)
		if win.Value == nil || *win.Value != 1_048_576 {
			t.Fatalf("expected 1048576, got %+v", win)
		}
		if win.Source != "family" || win.Reliability != "observed" {
			t.Fatalf("expected family/observed, got %+v", win)
		}
	})

	t.Run("claude [1m] suffix resolves to 1M", func(t *testing.T) {
		win := ResolveContextWindow("claude-sonnet-4-5[1m]", nil, nil)
		if win.Value == nil || *win.Value != 1_000_000 {
			t.Fatalf("expected 1000000, got %+v", win)
		}
		if win.Source != "modele" || win.Reliability != "official" {
			t.Fatalf("expected modele/official, got %+v", win)
		}
	})

	t.Run("standard claude 200k catalog including dated snapshot", func(t *testing.T) {
		for _, model := range []string{"claude-haiku-4-5", "claude-haiku-4-5-20251001", "claude-sonnet-4-5"} {
			win := ResolveContextWindow(model, nil, nil)
			if win.Value == nil || *win.Value != 200_000 {
				t.Fatalf("model %s: expected 200000, got %+v", model, win)
			}
			if win.Source != "catalogue" || win.Reliability != "official" {
				t.Fatalf("model %s: expected catalogue/official, got %+v", model, win)
			}
		}
	})

	t.Run("unknown model returns nil value with note", func(t *testing.T) {
		win := ResolveContextWindow("custom-local-model", nil, nil)
		if win.Value != nil || win.Source != "" || win.Note == "" {
			t.Fatalf("expected nil value and non-empty note, got %+v", win)
		}
	})
}

func TestResolveContextWindowCatalogParityAndSuffixes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		model      string
		wantWindow int
		wantSource string
		wantRel    string
	}{
		{"claude-opus-5-5", 1_000_000, "catalogue", "official"},
		{"claude-opus-5", 1_000_000, "catalogue", "official"},
		{"claude-opus-4-8", 1_000_000, "catalogue", "official"},
		{"claude-opus-4-7", 1_000_000, "catalogue", "official"},
		{"claude-opus-4-6", 1_000_000, "catalogue", "official"},
		{"claude-opus-4-5", 200_000, "catalogue", "official"},
		{"claude-opus-4", 200_000, "catalogue", "official"},
		{"claude-sonnet-5-5", 1_000_000, "catalogue", "observed"},
		{"claude-sonnet-5", 1_000_000, "catalogue", "official"},
		{"claude-sonnet-4-6", 1_000_000, "catalogue", "official"},
		{"claude-sonnet-4-5", 200_000, "catalogue", "official"},
		{"claude-sonnet-4", 200_000, "catalogue", "official"},
		{"claude-haiku-4-5", 200_000, "catalogue", "official"},
		{"claude-fable-5-1", 1_000_000, "catalogue", "official"},
		{"claude-fable-5", 1_000_000, "catalogue", "official"},
		{"glm-5.3", 1_000_000, "catalogue", "observed"},
		{"glm-5.3-flash", 1_000_000, "catalogue", "observed"},
		{"claude-haiku-5-1-20261101", 1_000_000, "family", "official"},
		{"gemini-4-argon-xhigh", 1_048_576, "catalogue", "observed"},
		{"gemini-4-future-xhigh", 1_048_576, "family", "observed"},
		{"glm-5.9-high", 1_000_000, "family", "observed"},
	}
	for _, tc := range cases {
		win := ResolveContextWindow(tc.model, nil, nil)
		if win.Value == nil || *win.Value != tc.wantWindow || win.Source != tc.wantSource || win.Reliability != tc.wantRel {
			t.Errorf("ResolveContextWindow(%q) = %+v (val=%v), want (%d, %q, %q)",
				tc.model, win, win.Value, tc.wantWindow, tc.wantSource, tc.wantRel)
		}
	}
}

func TestResolveContextWindowInstanceOverrides(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"catalog/families.json": &fstest.MapFile{Data: []byte(`{
			"schema_version": 1,
			"window_suffixes": {
				"[2m]": { "tokens": 2000000, "reliability": "official", "source": "2M window suffix" }
			},
			"families": [
				{
					"id": "custom-fam",
					"prefix": "custom-fam-",
					"provider": "openai",
					"context_window": { "tokens": 750000, "reliability": "observed", "source": "Override family" }
				}
			]
		}`)},
		"catalog/models.json": &fstest.MapFile{Data: []byte(`{
			"schema_version": 1,
			"models": {
				"custom-exact": {
					"provider": "openai",
					"context_window": { "tokens": 300000, "reliability": "official", "source": "Override model" }
				}
			}
		}`)},
	}

	cat, problems := LoadModelCatalogFromFS(fsys)
	if len(problems) != 0 {
		t.Fatalf("LoadModelCatalogFromFS problems: %v", problems)
	}

	if win := cat.ResolveContextWindow("custom-exact", nil, nil); win.Value == nil || *win.Value != 300_000 || win.Source != "catalogue" {
		t.Fatalf("override model window = %+v", win)
	}
	if win := cat.ResolveContextWindow("custom-fam-2-high", nil, nil); win.Value == nil || *win.Value != 750_000 || win.Source != "family" {
		t.Fatalf("override family window = %+v", win)
	}
	if win := cat.ResolveContextWindow("any-model[2m]", nil, nil); win.Value == nil || *win.Value != 2_000_000 || win.Source != "modele" {
		t.Fatalf("override [2m] suffix window = %+v", win)
	}
	if win := cat.ResolveContextWindow("any-model[1m]", nil, nil); win.Value == nil || *win.Value != 1_000_000 || win.Source != "modele" {
		t.Fatalf("shipped [1m] suffix must remain active = %+v", win)
	}
}

func TestResolveContextWindowClosestDeclarationWins(t *testing.T) {
	cases := []struct {
		name     string
		model    string
		declared []DeclaredModelWindow
		want     int
	}{
		{
			name:  "exact name beats another provider's free variant",
			model: "requesty/nvidia/nemotron-3-nano-omni-30b-a3b-reasoning",
			declared: []DeclaredModelWindow{
				{ID: "openrouter/nvidia/nemotron-3-nano-omni-30b-a3b-reasoning:free", Window: 256_000},
				{ID: "requesty/nvidia/nemotron-3-nano-omni-30b-a3b-reasoning", Window: 131_072},
			},
			want: 131_072,
		},
		{
			name:  "exact name beats a smaller free variant",
			model: "requesty/nvidia/nemotron-3-ultra-550b-a55b",
			declared: []DeclaredModelWindow{
				{ID: "openrouter/nvidia/nemotron-3-ultra-550b-a55b:free", Window: 1_000_000},
				{ID: "requesty/nvidia/nemotron-3-ultra-550b-a55b", Window: 1_048_576},
			},
			want: 1_048_576,
		},
		{
			name:     "without an exact declaration the effort variant still answers",
			model:    "gpt-5.6-sol",
			declared: []DeclaredModelWindow{{ID: "gpt-5.6-sol-high", Window: 123_456}},
			want:     123_456,
		},
		{
			name:  "the least shortened declaration wins",
			model: "vendor/gpt-5.6-sol",
			declared: []DeclaredModelWindow{
				{ID: "gpt-5.6-sol-high", Window: 100_000},
				{ID: "gpt-5.6-sol", Window: 200_000},
			},
			want: 200_000,
		},
		{
			name:  "equally close declarations give the smallest window",
			model: "gpt-5.6-sol",
			declared: []DeclaredModelWindow{
				{ID: "first/gpt-5.6-sol", Window: 300_000},
				{ID: "second/gpt-5.6-sol", Window: 200_000},
			},
			want: 200_000,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reversed := slices.Clone(tc.declared)
			slices.Reverse(reversed)
			for _, declared := range [][]DeclaredModelWindow{tc.declared, reversed} {
				win := ResolveContextWindow(tc.model, nil, declared)
				if win.Value == nil || *win.Value != tc.want || win.Source != "connector" {
					t.Fatalf("declared %v: got %+v, want %d from connector", declared, win, tc.want)
				}
			}
		})
	}
}
