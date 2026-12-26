package gemini

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/catalog"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// Output of `agy models` from agy 1.5.14, measured on a Linux server.
const modelsOutput = "Fetching available models...\n" +
	"gemini-4-neon-high\tGemini 4 Neon (High)\n" +
	"gemini-4-neon-medium\tGemini 4 Neon (Medium)\n" +
	"gemini-4-argon-high\tGemini 4 Argon (High)\n" +
	"gemini-pro-orchestrator-argon\tOrchestrator (Argon)\n" +
	"gemini-pro-orchestrator\tOrchestrator (Carbon)\n" +
	"claude-opus-5-5-medium\tClaude Opus 5.5 (Medium)\n" +
	"gpt-oss-120b-medium\tGPT-OSS 120B (Medium)\n" +
	"modele-futur-inconnu\tModèle Futur\n"

func geminiTestCatalog() *catalog.Snapshot {
	return catalog.NewSnapshot(apiv3.ModelCatalogResponse{
		Version: "gem-v1",
		Tools: map[string]apiv3.CatalogTool{
			"gemini": {
				FallbackModels: []string{"gemini-4-neon-medium"},
				DefaultModel:   "gemini-4-neon-medium",
			},
		},
		Models: map[string]apiv3.CatalogModel{
			"gemini-4-neon": {
				DisplayName:   "Gemini 4 Neon (Medium)",
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
			},
			"gemini-4-argon": {
				RetiredInTools: []string{"gemini"},
				ContextWindow:  &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
			},
			"gemini-pro-orchestrator": {
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
			},
			"gemini-pro-orchestrator-argon": {
				RetiredInTools: []string{"gemini"},
				ContextWindow:  &apiv3.CatalogContextWindow{Tokens: 1_048_576, Reliability: apiv3.CatalogReliabilityObserved},
			},
			"claude-opus-5-5": {
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 1_000_000, Reliability: apiv3.CatalogReliabilityOfficial},
			},
			"gpt-oss-120b": {
				ContextWindow: &apiv3.CatalogContextWindow{Tokens: 131_072, Reliability: apiv3.CatalogReliabilityObserved},
			},
		},
	})
}

func TestModels(t *testing.T) {
	cat := geminiTestCatalog()
	l := outputModelsWithCatalog(modelsOutput, cat)
	if len(l) != 6 || l[1].ID != DefaultModel || !l[1].Default || l[0].Default || l[2].Label != "Orchestrator (Carbon)" {
		t.Fatalf("catalogue (argon doit être écarté, neon-medium en défaut) : %+v", l)
	}
	for _, m := range l {
		if m.ID == "gemini-4-argon-high" || m.ID == "gemini-pro-orchestrator-argon" {
			t.Fatalf("modèle Argon non retiré : %+v", m)
		}
	}
	want := []int{1_048_576, 1_048_576, 1_048_576, 1_000_000, 131_072, 0}
	for i, w := range want {
		if l[i].Window != w {
			t.Fatalf("fenêtre %s : reçu %d, attendu %d", l[i].ID, l[i].Window, w)
		}
	}
	if r := fallbackModels(); len(r) != 1 || r[0].Window != 1_048_576 {
		t.Fatalf("repli : %+v", r)
	}
	if ModelEffort("gemini-4-argon-high") != "high" || ModelEffort("gemini-pro-orchestrator") != "" {
		t.Fatal("effort")
	}

	// Pre-fetch without catalog keeps only minimal DefaultModel fallback and filters nothing.
	preFetch := outputModels(modelsOutput)
	if len(preFetch) != 8 {
		t.Fatalf("expected 8 models without catalog retired list, got %d", len(preFetch))
	}
}

func TestAgentCatalogModelsFiltersRetiredAndFallsBack(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "agy")
	if err := os.WriteFile(bin, []byte("agy"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &Agent{
		home:       home,
		candidates: func() []string { return []string{bin} },
		readModels: func(string) (string, error) { return modelsOutput, nil },
		Journal:    func(string) {},
	}
	a.WireCatalog(geminiTestCatalog())
	got := a.CatalogModels()
	if len(got) != 6 || got[0].Window != 1_048_576 {
		t.Fatalf("wired CatalogModels = %+v", got)
	}
	for _, m := range got {
		if m.ID == "gemini-4-argon-high" || m.ID == "gemini-pro-orchestrator-argon" {
			t.Fatalf("retired model leaked into CatalogModels: %+v", m)
		}
	}

	// Without CLI binary, falls back to wired catalog fallback_models.
	aFallback := &Agent{
		home:       home,
		candidates: func() []string { return nil },
	}
	aFallback.WireCatalog(geminiTestCatalog())
	fb := aFallback.CatalogModels()
	if len(fb) != 1 || fb[0].ID != DefaultModel || !fb[0].Default || fb[0].Window != 1_048_576 {
		t.Fatalf("wired fallback = %+v", fb)
	}
}

// a refusal of the guard rail (never gemini outside a git repository…) is
// definitive — said once, not replayed on each attempt.
func TestDefinitiveRefusal(t *testing.T) {
	r := contract.NewRefusal("jamais gemini hors d'un projet git : %s n'est dans aucun projet", "/x")
	if !finalRefusal(r) {
		t.Fatal("un refus du garde-fou doit être définitif")
	}
	if finalRefusal(fmt.Errorf("agy introuvable")) {
		t.Fatal("une erreur ordinaire reste transitoire")
	}
	if finalRefusal(nil) {
		t.Fatal("pas d'erreur, pas de refus")
	}
}

func TestGeminiFailureSignsAndModelGone(t *testing.T) {
	for _, msg := range []string{
		"HTTP 429 Too Many Requests",
		"MODEL_CAPACITY_EXHAUSTED: no capacity available",
		"status: 429 rate-limited",
		"error 429",
	} {
		if !OutOfCreditSign(msg) {
			t.Errorf("OutOfCreditSign(%q) = false, want true", msg)
		}
	}
	for _, msg := range []string{
		"OAuth token expired, please sign in again",
		"OAuth error: invalid_grant",
		"UNAUTHENTICATED: credentials expired",
	} {
		if !contract.HasFailureSign(Tool, contract.MarkSignedOut, msg) {
			t.Errorf("MarkSignedOut(%q) = false, want true", msg)
		}
	}

	a := trialAgent(t)
	var events []contract.TurnResult
	a.OnTurn(func(r contract.TurnResult) { events = append(events, r) })
	for _, msg := range []string{
		"Requested model is not supported",
		"Unsupported model requested",
		"Model unavailable for this account",
	} {
		if !a.modelGone("k-mg", false, msg) {
			t.Errorf("modelGone(%q) = false, want true", msg)
		}
	}
	if len(events) != 3 {
		t.Fatalf("expected 3 gave-up events, got %d", len(events))
	}
	for _, ev := range events {
		if !ev.GaveUp {
			t.Fatalf("expected GaveUp=true, got %+v", ev)
		}
	}
}
