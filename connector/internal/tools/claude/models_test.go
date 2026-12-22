package claude

// The model catalog — the machine config takes priority, then the Anthropic
// account (cache: a successful read is good for 1 h, a failure gives 5 min of
// peace, the last success survives), otherwise the static fallback, and the
// default is marked only when the tool's settings say so. No network: the API
// read is injected.

import (
	"errors"
	"odea/connector/internal/testhome"
	"os"
	"path/filepath"
	"testing"
	"time"

	"odea/connector/internal/catalog"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

func claudeBench(t *testing.T, conf *config.ToolConfig) *Claude {
	t.Helper()
	testhome.Set(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	return New(machine.LocalePath(), conf, nil)
}

// Without an account (API read failing) and before catalog fetch: minimal
// safe static fallback.
func TestCatalogStaticFallback(t *testing.T) {
	c := claudeBench(t, nil)
	c.readAPIModels = func() ([]contract.CatalogModel, error) {
		return nil, errors.New("compte muet")
	}
	l := c.CatalogModels()
	if len(l) != len(staticModels) {
		t.Fatalf("le repli statique (%d modèles) : %d rendus", len(staticModels), len(l))
	}
	for i, m := range l {
		if m.ID != staticModels[i].ID || m.Label != "" || m.Default || m.Window != staticModels[i].Window {
			t.Fatalf("entrée %d inattendue : %+v", i, m)
		}
	}
}

func TestCatalogWiredFallbackAndWindowEnrichment(t *testing.T) {
	snap := catalog.NewSnapshot(apiv3.ModelCatalogResponse{
		Version: "v1",
		WindowSuffixes: map[string]apiv3.CatalogContextWindow{
			"[1m]": {Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
		},
		Tools: map[string]apiv3.CatalogTool{
			"claude-code": {
				FallbackModels: []string{"claude-opus-5-5", "claude-opus-4-5-20251101"},
			},
		},
		Models: map[string]apiv3.CatalogModel{
			"claude-opus-5-5": {
				DisplayName:   "Opus 5.5",
				Aliases:       []string{"claude-opus-5.5"},
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
			"claude-opus-4-5-20251101": {
				DisplayName:   "Opus 4.5",
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 200_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
		},
	})

	// Fallback path uses server catalog fallback_models when API fails.
	c := claudeBench(t, nil)
	c.WireCatalog(snap)
	c.readAPIModels = func() ([]contract.CatalogModel, error) {
		return nil, errors.New("api offline")
	}
	fb := c.CatalogModels()
	if len(fb) != 2 || fb[0].ID != "claude-opus-5-5" || fb[0].Window != 1_000_000 ||
		fb[1].ID != "claude-opus-4-5-20251101" || fb[1].Window != 200_000 {
		t.Fatalf("wired fallback = %+v", fb)
	}

	// API models missing max_input_tokens are enriched via aliases and [1m] suffixes.
	c2 := claudeBench(t, nil)
	c2.WireCatalog(snap)
	c2.readAPIModels = func() ([]contract.CatalogModel, error) {
		return []contract.CatalogModel{
			{ID: "claude-opus-5.5", Window: 0},
			{ID: "claude-opus-4-5-20251101[1m]", Window: 0},
		}, nil
	}
	got := c2.CatalogModels()
	if len(got) != 2 || got[0].Window != 1_000_000 || got[1].Window != 1_000_000 {
		t.Fatalf("enriched windows = %+v", got)
	}
}

// The successful read serves for one hour: two requests, a single call.
func TestDynamicCatalogCached(t *testing.T) {
	c := claudeBench(t, nil)
	calls := 0
	c.readAPIModels = func() ([]contract.CatalogModel, error) {
		calls++
		return []contract.CatalogModel{{ID: "claude-opus-5-5"}, {ID: "claude-sonnet-5-5"}}, nil
	}
	l := c.CatalogModels()
	if len(l) != 2 || l[0].ID != "claude-opus-5-5" {
		t.Fatalf("le catalogue du compte : %v", l)
	}
	if l = c.CatalogModels(); len(l) != 2 || calls != 1 {
		t.Fatalf("une lecture fraîche ne se redouble pas : %d appel(s)", calls)
	}
	// stale: re-read
	c.modelsTriedAt = time.Now().Add(-2 * time.Hour)
	c.CatalogModels()
	if calls != 2 {
		t.Fatalf("une lecture périmée se refait : %d appel(s)", calls)
	}
}

// A failure does not replace the last success; without any success, the static
// fallback — and the failure is not repeated right away.
func TestCatalogFailureKeepsSuccess(t *testing.T) {
	c := claudeBench(t, nil)
	silentOnes := false
	c.readAPIModels = func() ([]contract.CatalogModel, error) {
		if silentOnes {
			return nil, errors.New("api morte")
		}
		return []contract.CatalogModel{{ID: "claude-opus-5-5"}}, nil
	}
	c.CatalogModels()
	silentOnes = true
	c.modelsTriedAt = time.Now().Add(-2 * time.Hour) // stale: we retry
	if l := c.CatalogModels(); len(l) != 1 || l[0].ID != "claude-opus-5-5" {
		t.Fatalf("l'échec garde la dernière réussite : %v", l)
	}
	if l := c.CatalogModels(); len(l) != 1 {
		t.Fatalf("l'échec ne se redouble pas dans la foulée : %v", l)
	}
	c.modelsRead = nil
	if l := c.CatalogModels(); len(l) != len(staticModels) {
		t.Fatalf("sans aucune réussite, le repli statique : %v", l)
	}
}

// The tool's section in the config replaces everything — strings and described
// entries, as the server-side declaration — without touching the account.
func TestCatalogConfigTakesPriority(t *testing.T) {
	conf := &config.ToolConfig{Models: []config.ModelConfig{{ID: "claude-opus-5-5", Bare: true},
		{ID: "claude-sonnet-5-5", Label: "Sonnet 5.5", Default: true}}}
	c := claudeBench(t, conf)
	c.readAPIModels = func() ([]contract.CatalogModel, error) {
		t.Fatal("la config posée, le compte n'est pas lu")
		return nil, nil
	}
	l := c.CatalogModels()
	if len(l) != 2 || l[0].ID != "claude-opus-5-5" || l[0].Default {
		t.Fatalf("entrée nue : %+v", l[0])
	}
	if l[1].Label != "Sonnet 5.5" || !l[1].Default {
		t.Fatalf("entrée décrite : %+v", l[1])
	}
}

// The marked default is that of the tool's SETTINGS (settings.json, "model")
// when it is in the catalog — absent, no entry is marked.
func TestToolSettingsDefault(t *testing.T) {
	c := claudeBench(t, nil)
	c.readAPIModels = func() ([]contract.CatalogModel, error) {
		return []contract.CatalogModel{{ID: "claude-opus-5-5"}, {ID: "claude-sonnet-5-5"}}, nil
	}
	os.MkdirAll(c.root, 0o700)
	os.WriteFile(filepath.Join(c.root, "settings.json"),
		[]byte(`{"model": "claude-sonnet-5-5"}`), 0o600)
	l := c.CatalogModels()
	if l[0].Default || !l[1].Default {
		t.Fatalf("le défaut marqué est celui des réglages : %v", l)
	}
	if l2 := c.CatalogModels(); l2[0].Default || !l2[1].Default {
		t.Fatalf("le cache n'est pas marqué en place : %v", l2)
	}
}

// The service's response (observed shape, windows included): the readable
// identifiers, in order, silent entries set aside; `max_input_tokens` carried by
// each — absent, null or not an integer: 0, the field is not sent. Without
// network.
func TestResponseModels(t *testing.T) {
	l, err := responseModels([]byte(`{"data": [
	  {"id": "claude-opus-5-5", "display_name": "Opus", "max_input_tokens": 1000000},
	  {"type": "model", "id": "claude-haiku-4-5-20251001", "max_input_tokens": 200000},
	  {"id": "claude-fable-5-1", "max_input_tokens": null},
	  {"id": "claude-fable-5", "max_input_tokens": "beaucoup"},
	  {"id": ""},
	  {"id": "  "},
	  {"pas": "d'identifiant"}]}`))
	if err != nil || len(l) != 4 {
		t.Fatalf("réponse : %v %v", l, err)
	}
	if l[0].ID != "claude-opus-5-5" || l[0].Window != 1000000 {
		t.Fatalf("fenêtre portée : %+v", l[0])
	}
	if l[1].ID != "claude-haiku-4-5-20251001" || l[1].Window != 200000 {
		t.Fatalf("fenêtre portée : %+v", l[1])
	}
	if l[2].Window != 0 || l[3].Window != 0 {
		t.Fatalf("sans max_input_tokens lisible, pas de fenêtre : %+v %+v", l[2], l[3])
	}
	if _, err := responseModels([]byte(`{"data": []}`)); err == nil {
		t.Fatal("aucun modèle : une erreur")
	}
	if _, err := responseModels([]byte("pas json")); err == nil {
		t.Fatal("illisible : une erreur")
	}
}

// AnthropicModels stops BEFORE any network when the credentials are missing —
// the only errors that do not depend on the service.
func TestAnthropicModelsWithoutCredentials(t *testing.T) {
	if _, err := AnthropicModels(filepath.Join(t.TempDir(), "absent.json")); err == nil {
		t.Fatal("identifiants absents : une erreur")
	}
	f := filepath.Join(t.TempDir(), ".credentials.json")
	os.WriteFile(f, []byte(`{"autre": true}`), 0o600)
	if _, err := AnthropicModels(f); err == nil {
		t.Fatal("sans jeton : une erreur")
	}
}
