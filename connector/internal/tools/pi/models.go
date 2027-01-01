package pi

// Models are read from Pi itself (RPC `get_available_models`, the registry `--list-models` prints): the catalog is what Pi really offers.
// Credentials are Pi's own (auth.json or the provider's env var): no key is copied from another tool's configuration.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/opencode"
)

// The model id may carry slashes, a `:variant` and a leading `~` (OpenRouter featured mark).
var modelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}/[~A-Za-z0-9][A-Za-z0-9._:/@+~-]{0,98}$`)

func ModelAllowedFor(model string, freeOnly bool) error {
	model = strings.TrimSpace(model)
	if !modelRe.MatchString(model) || len(model) > 100 {
		return fmt.Errorf("unreadable model %q for pi (expected provider/model)", model)
	}
	provider, _, _ := strings.Cut(model, "/")
	if freeOnly && !opencode.ZeroCostModel(provider, model) {
		return fmt.Errorf("model %q refused: only zero-cost models of provider %s may be launched on a free account", model, provider)
	}
	return nil
}

type verboseModel struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Provider      string `json:"provider"`
	ContextWindow int    `json:"contextWindow"`
}

func ParseModelsRecord(raw []byte) ([]verboseModel, error) {
	var rec struct {
		Type    string `json:"type"`
		Command string `json:"command"`
		Success bool   `json:"success"`
		Data    struct {
			Models []verboseModel `json:"models"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		return nil, err
	}
	if rec.Type == "response" && !rec.Success {
		return nil, fmt.Errorf("pi refused get_available_models")
	}
	return rec.Data.Models, nil
}

// Each built-in provider's key variable, as Pi's providers.md documents it.
var providerEnvVars = map[string]string{
	"anthropic": "ANTHROPIC_API_KEY", "openai": "OPENAI_API_KEY", "google": "GEMINI_API_KEY",
	"mistral": "MISTRAL_API_KEY", "groq": "GROQ_API_KEY", "cerebras": "CEREBRAS_API_KEY",
	"xai": "XAI_API_KEY", "openrouter": "OPENROUTER_API_KEY", "deepseek": "DEEPSEEK_API_KEY",
	"nvidia": "NVIDIA_API_KEY", "github-copilot": "COPILOT_GITHUB_TOKEN",
	"zai": "ZAI_API_KEY", "zai-cn": "ZAI_CODING_CN_API_KEY", "opencode": "OPENCODE_API_KEY",
	"huggingface": "HF_TOKEN", "fireworks": "FIREWORKS_API_KEY", "together": "TOGETHER_API_KEY",
	"baseten": "BASETEN_API_KEY", "moonshot": "MOONSHOT_API_KEY", "minimax": "MINIMAX_API_KEY",
	"qwen-team": "QWEN_TOKEN_PLAN_TEAM_API_KEY", "qwen-individual": "QWEN_TOKEN_PLAN_INDIVIDUAL_API_KEY",
	"xiaomi": "XIAOMI_API_KEY", "vercel-ai-gateway": "AI_GATEWAY_API_KEY", "radius": "RADIUS_API_KEY",
}

// Pi's configuration directory: PI_CODING_AGENT_DIR, else ~/.pi/agent.
func (a *Agent) agentDir() string {
	if a.getenv != nil {
		if d := strings.TrimSpace(a.getenv("PI_CODING_AGENT_DIR")); d != "" {
			return machine.Expand(d)
		}
	}
	if a.Home == "" {
		return ""
	}
	return filepath.Join(a.Home, ".pi", "agent")
}

// Keys only: no credential value is ever read.
func (a *Agent) readAuthProviders() map[string]bool {
	out := map[string]bool{}
	for _, name := range []string{"auth.json", "models.json"} {
		raw, err := os.ReadFile(filepath.Join(a.agentDir(), name))
		if err != nil {
			continue
		}
		var doc map[string]json.RawMessage
		if json.Unmarshal(raw, &doc) != nil {
			continue
		}
		keys := doc
		if name == "models.json" {
			var wrap struct {
				Providers map[string]json.RawMessage `json:"providers"`
			}
			if json.Unmarshal(raw, &wrap) == nil && wrap.Providers != nil {
				keys = wrap.Providers
			} else {
				continue
			}
		}
		for k := range keys {
			out[strings.ToLower(strings.TrimSpace(k))] = true
		}
	}
	return out
}

// Only the presence of a key is read, never its value.
func (a *Agent) piReadable(provider string) bool {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return false
	}
	if a.getenv != nil && !a.hasManagedAPIAccount(provider) {
		if env, ok := providerEnvVars[provider]; ok && strings.TrimSpace(a.getenv(env)) != "" {
			return true
		}
	}
	if a.readAuth != nil {
		if a.readAuth()[provider] {
			return true
		}
	}
	return false
}

type modelsCache struct {
	mu      sync.Mutex
	binary  string
	modTime time.Time
	triedAt time.Time
	models  []verboseModel
	ok      bool
	// Guarded by Agent.mmu.
	querying bool
}

const (
	modelsFreshness = 6 * time.Hour
	modelsRetry     = 5 * time.Minute
)

// The query runs outside the lock, one at a time; the previous list is served meanwhile, so a slow Pi never holds every reading.
func (a *Agent) allModels() []verboseModel {
	bin := a.binary("")
	if bin == "" {
		return nil
	}
	var modTime time.Time
	if st, err := os.Stat(bin); err == nil {
		modTime = st.ModTime()
	}
	a.mmu.Lock()
	if a.cache.binary == bin && a.cache.modTime.Equal(modTime) && time.Since(a.cache.triedAt) < modelsFreshness && a.cache.ok {
		models := a.cache.models
		a.mmu.Unlock()
		return models
	}
	if a.cache.binary == bin && a.cache.modTime.Equal(modTime) && time.Since(a.cache.triedAt) < modelsRetry && !a.cache.ok {
		a.mmu.Unlock()
		return nil
	}
	if a.cache.querying {
		models := a.cache.models
		a.mmu.Unlock()
		return models
	}
	a.cache.querying = true
	a.mmu.Unlock()
	env := stripEnvKeys(a.turnEnv(a.confEnv(), ""), a.managedAPIKeyEnvVars(), a.Goos == "windows")
	models, err := a.queryModels(bin, env)
	a.mmu.Lock()
	a.cache = modelsCache{binary: bin, modTime: modTime, triedAt: time.Now(), models: models, ok: err == nil}
	a.mmu.Unlock()
	return models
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
		prov = a.defaultProvider()
	}
	return a.CatalogModelsFor(prov)
}

func (a *Agent) CatalogModelsForAccount(spec contract.AccountCatalogSpec) []contract.CatalogModel {
	if spec.OdeaManaged() {
		return a.managedCatalog(spec)
	}
	if !isAPIAccountType(spec.AccountType) {
		return a.catalogFor(spec.Provider, spec.FreeOnly())
	}
	normProvider := strings.ToLower(strings.TrimSpace(spec.Provider))
	if normProvider == "" {
		return nil
	}
	envVar, secret, err := a.resolveAPISecret(normProvider, spec.AccountKey)
	if err != nil {
		return nil
	}
	if kept, ok := a.configuredModels(normProvider, spec.FreeOnly()); ok {
		return kept
	}
	return filterCatalogModels(normProvider, a.allModelsForAPI(normProvider, envVar, secret), spec.FreeOnly())
}

func (a *Agent) configuredModels(provider string, freeOnly bool) ([]contract.CatalogModel, bool) {
	list := contract.ConfModels(a.Conf)
	if list == nil {
		return nil, false
	}
	var kept []contract.CatalogModel
	for _, m := range list {
		if strings.HasPrefix(m.ID, provider+"/") && ModelAllowedFor(m.ID, freeOnly) == nil {
			kept = append(kept, m)
		}
	}
	return kept, true
}

func (a *Agent) CatalogModelsFor(provider string) []contract.CatalogModel {
	return a.catalogFor(provider, true)
}

func (a *Agent) catalogFor(provider string, freeOnly bool) []contract.CatalogModel {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return nil
	}
	if kept, ok := a.configuredModels(provider, freeOnly); ok {
		return kept
	}
	if !a.piReadable(provider) {
		return nil
	}
	return filterCatalogModels(provider, a.allModels(), freeOnly)
}

func filterCatalogModels(provider string, rawModels []verboseModel, freeOnly bool) []contract.CatalogModel {
	var out []contract.CatalogModel
	for _, m := range rawModels {
		if !strings.EqualFold(m.Provider, provider) || m.ID == "" {
			continue
		}
		id := provider + "/" + m.ID
		if ModelAllowedFor(id, freeOnly) != nil {
			continue
		}
		label := m.Name
		if label == "" {
			label = m.ID
		}
		out = append(out, contract.CatalogModel{
			ID:     id,
			Label:  strings.TrimSpace(contract.Truncate(strings.Join(strings.Fields(label), " "), contract.MaxModelLabel)),
			Window: m.ContextWindow,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		fi := opencode.ZeroCostModel(provider, out[i].ID)
		fj := opencode.ZeroCostModel(provider, out[j].ID)
		if fi != fj {
			return fi
		}
		if out[i].Window != out[j].Window {
			return out[i].Window > out[j].Window
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > contract.MaxModels {
		out = out[:contract.MaxModels]
	}
	return out
}

func (a *Agent) defaultProvider() string {
	a.Mu.Lock()
	prov := a.AccountProvider
	a.Mu.Unlock()
	if prov != "" {
		return prov
	}
	var best string
	for _, m := range a.allModels() {
		p := strings.ToLower(m.Provider)
		if p != "" && a.piReadable(p) && (best == "" || p < best) {
			best = p
		}
	}
	return best
}

func (a *Agent) windowOf(model string) int {
	if model == "" {
		return 0
	}
	provider, id, ok := strings.Cut(model, "/")
	if !ok {
		return 0
	}
	for _, m := range a.allModels() {
		if strings.EqualFold(m.Provider, provider) && m.ID == id {
			return m.ContextWindow
		}
	}
	a.mmu.Lock()
	var cachedModels []verboseModel
	if cached := a.apiCache[strings.ToLower(strings.TrimSpace(provider))]; cached != nil {
		cachedModels = cached.models
	}
	a.mmu.Unlock()
	for _, entry := range cachedModels {
		if strings.EqualFold(entry.Provider, provider) && entry.ID == id {
			return entry.ContextWindow
		}
	}
	return 0
}
