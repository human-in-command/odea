package dsh

// dsh has no `--model` flag: a turn's model is set by a `--patch` overlay on `agent-default-model`, which the adapter writes per conversation under its state. The Odea provider `local` is served by the `deepseek-official` route with DEEPSEEK_BASE_URL (a local OpenAI/Anthropic-compatible endpoint); the other providers name the llm-pi-ai builtin route of the same name.
// The zero-cost rule is opencode.ZeroCostModel, shared rather than copied.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
	"odea/connector/internal/tools/opencode"
)

// modelRe: `provider/model`, as the server route takes it (the model id may
// itself carry slashes and a `:variant`).
var modelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}/[~A-Za-z0-9][A-Za-z0-9._:/@+~-]{0,98}$`)

// The route always comes from the Odea provider, never from the model's prefix: on a
// local subscription that prefix is the endpoint's id (turnspine.LocalProvider).
func routeFor(provider string) string {
	if strings.ToLower(strings.TrimSpace(provider)) == "local" {
		return "deepseek-official"
	}
	return strings.ToLower(strings.TrimSpace(provider))
}

func ModelAllowedFor(model string, freeOnly bool) error {
	model = strings.TrimSpace(model)
	if !modelRe.MatchString(model) || len(model) > 100 {
		return fmt.Errorf("unreadable model %q for dsh (expected provider/model)", model)
	}
	provider, _, _ := strings.Cut(model, "/")
	if freeOnly && !opencode.ZeroCostModel(provider, model) {
		return fmt.Errorf("model %q refused: only zero-cost models of provider %s may be launched on a free account", model, provider)
	}
	return nil
}

// Keys only: no value is ever read. A route whose variable is set in the launch
// environment is readable by dsh.
var routeEnvVars = map[string][]string{
	"deepseek-official": {"DEEPSEEK_API_KEY"},
	"anthropic":         {"ANTHROPIC_API_KEY"},
	"openai":            {"OPENAI_API_KEY"},
	"google":            {"GEMINI_API_KEY"},
	"mistral":           {"MISTRAL_API_KEY"},
	"groq":              {"GROQ_API_KEY"},
	"xai":               {"XAI_API_KEY"},
	"openrouter":        {"OPENROUTER_API_KEY"},
	"zai":               {"ZAI_API_KEY"},
	"moonshotai":        {"MOONSHOT_API_KEY"},
	"nvidia":            {"NVIDIA_API_KEY"},
	"opencode":          {"OPENCODE_API_KEY"},
	"huggingface":       {"HF_TOKEN"},
	"fireworks":         {"FIREWORKS_API_KEY"},
	"together":          {"TOGETHER_API_KEY"},
	"minimax":           {"MINIMAX_API_KEY"},
}

func envValue(env []string, key string) string {
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if k == key {
			return v
		}
	}
	return ""
}

// Provider "local" requires DEEPSEEK_BASE_URL: without it dsh would call the paid DeepSeek
// address, so the launch is refused. Any other provider has DEEPSEEK_BASE_URL stripped, so a
// deepseek-official account never inherits a local address.
func (a *Agent) routeEnv(env []string, provider string) ([]string, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "local" {
		if strings.TrimSpace(envValue(env, "DEEPSEEK_BASE_URL")) == "" {
			return nil, contract.NewRefusal("the local account requires DEEPSEEK_BASE_URL (the local endpoint's address) " +
				"in the launch environment (outils.dsh.env, or the spawn's env): refused rather than calling the default DeepSeek API address")
		}
		return env, nil
	}
	if provider == "" {
		return env, nil
	}
	var out []string
	stripped := false
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); k == "DEEPSEEK_BASE_URL" {
			stripped = true
			continue
		}
		out = append(out, kv)
	}
	if stripped {
		a.SpineJournal("DEEPSEEK_BASE_URL stripped from the turn environment: provider %s is not the local account", provider)
	}
	return out, nil
}

// Judged on the environment the turn will really have; only the presence of a key is read,
// never its value.
func (a *Agent) dshReadable(provider string, env []string) bool {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return false
	}
	if provider == "local" {
		// local is readable ONLY with the local endpoint's address (or a custom
		// "local" route in the headless profile): a bare DEEPSEEK_API_KEY would
		// send the run to the paid DeepSeek API.
		if strings.TrimSpace(envValue(env, "DEEPSEEK_BASE_URL")) != "" {
			return true
		}
		if a.readRoutes != nil && a.readRoutes()["local"] {
			return true
		}
		return false
	}
	route := routeFor(provider)
	for _, name := range routeEnvVars[route] {
		if strings.TrimSpace(envValue(env, name)) != "" {
			return true
		}
	}
	if a.readRoutes != nil {
		if a.readRoutes()[route] {
			return true
		}
	}
	return false
}

// Keys only: no value is ever read.
func (a *Agent) readProfileRoutes() map[string]bool {
	out := map[string]bool{}
	raw, err := os.ReadFile(filepath.Join(a.homeDir, "profiles", "headless", "cordis.patch.yml"))
	if err != nil {
		return out
	}
	inProviders := false
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "providers:") {
			inProviders = true
			continue
		}
		if inProviders {
			if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				inProviders = false
				continue
			}
			key := strings.TrimSuffix(strings.TrimSpace(strings.SplitN(trimmed, ":", 2)[0]), ":")
			if key != "" && !strings.HasPrefix(key, "#") && !strings.HasPrefix(key, "-") {
				out[strings.ToLower(key)] = true
			}
		}
	}
	return out
}

// The adapter writes these files itself, so a flat read of the two keys under the entry
// suffices: no YAML parser.
func modelPatch(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	provider, model := "", ""
	inEntry := false
	for _, line := range strings.Split(string(raw), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "- id:") || strings.HasPrefix(t, "-id:") {
			inEntry = true
			continue
		}
		if inEntry && strings.HasPrefix(t, "provider:") {
			provider = strings.TrimSpace(strings.TrimPrefix(t, "provider:"))
		}
		if inEntry && strings.HasPrefix(t, "model:") {
			model = strings.TrimSpace(strings.TrimPrefix(t, "model:"))
		}
	}
	provider = strings.Trim(provider, `"'`)
	model = strings.Trim(model, `"'`)
	if provider == "" || model == "" {
		return "", fmt.Errorf("patch %s sets no agent-default-model provider/model", path)
	}
	return routeFor(provider) + "/" + model, nil
}

// The model written is the reference without its first segment, which on a local
// subscription is the endpoint's id, never the dsh route.
func (a *Agent) writePatch(key, provider, model string, paidKey bool) (string, error) {
	if model == "" {
		return "", nil
	}
	if err := ModelAllowedFor(model, !paidKey); err != nil {
		return "", err
	}
	route := routeFor(provider)
	_, rest, _ := strings.Cut(model, "/")
	if rest == "" {
		rest = model
	}
	body := "- id: agent-default-model\n  config:\n    provider: " + route + "\n    model: " + rest + "\n"
	if err := os.MkdirAll(a.patchesDir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(a.patchesDir, state.Safe(key)+".yml")
	if err := machine.WriteAtomic(path, []byte(body), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (a *Agent) WireAccountProvider(provider string) {
	a.Mu.Lock()
	a.AccountProvider = strings.ToLower(strings.TrimSpace(provider))
	a.Mu.Unlock()
}

func (a *Agent) CatalogModels() []contract.CatalogModel {
	a.Mu.Lock()
	prov := a.AccountProvider
	a.Mu.Unlock()
	if prov == "" {
		prov = "openrouter"
	}
	return a.CatalogModelsFor(prov)
}

func (a *Agent) CatalogModelsFor(provider string) []contract.CatalogModel {
	return a.catalogFor(provider, true)
}

// dsh lists no models on its CLI: the server's level files (dsh__<provider>.json) pick
// the model, and the launch re-checks it.
func (a *Agent) catalogFor(provider string, freeOnly bool) []contract.CatalogModel {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return nil
	}
	l := contract.ConfModels(a.Conf)
	if l == nil {
		return nil
	}
	var out []contract.CatalogModel
	for _, m := range l {
		if strings.HasPrefix(m.ID, provider+"/") && ModelAllowedFor(m.ID, freeOnly) == nil {
			out = append(out, m)
		}
	}
	return out
}
