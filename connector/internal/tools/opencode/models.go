package opencode

// OpenRouter refuses a paid model on this machine's $0-capped key (HTTP 403,
// "Key limit exceeded"): the guard refuses it before any spawn. Kilo and
// Requesty follow the same rule (see ZeroCostModel).

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
)

const (
	FreeProvider = "openrouter"
	freeSuffix   = ":free"
	// Served without any account (OpenCode Zen): the fallback when no account's
	// provider is wired; only its zero-cost models are read.
	KeylessProvider = "opencode"
	// Exact identifier, not a `:free` suffix: each request goes to a model free at
	// call time, so a set level does not go stale when a `:free` model leaves the tier.
	FreeRouter       = FreeProvider + "/" + FreeProvider + "/free"
	KiloProvider     = "kilo"
	KiloFreeRouter   = KiloProvider + "/kilo-auto/free"
	RequestyProvider = "requesty"

	modelsFreshness = 6 * time.Hour
	modelsRetry     = 5 * time.Minute
)

func freeModel(id string) bool {
	return strings.HasSuffix(id, freeSuffix) || id == FreeRouter
}

func ZeroCostModel(provider, model string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case FreeProvider:
		return freeModel(model)
	case KiloProvider:
		return kiloFreeModel(model)
	case RequestyProvider:
		return requestyWhitelistedModel(model)
	}
	return true
}

func kiloFreeModel(id string) bool {
	return strings.HasSuffix(id, freeSuffix) || id == KiloFreeRouter
}

// Mirrors `provider.requesty.whitelist` of the machine's OpenCode configuration:
// keep both in step. Full identifiers, lowercased.
var RequestyWhitelist = map[string]bool{
	RequestyProvider + "/google/gemma-4-31b-it":                         true,
	RequestyProvider + "/nvidia/nemotron-3-ultra-550b-a55b":             true,
	RequestyProvider + "/nvidia/nemotron-3.5-lightning-30b-a3b":         true,
	RequestyProvider + "/nvidia/nemotron-3-nano-omni-30b-a3b-reasoning": true,
}

func requestyWhitelistedModel(id string) bool {
	return RequestyWhitelist[strings.ToLower(id)]
}

// `provider/model` as `--model` takes it: the model may carry slashes and a `:variant`.
var modelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}/[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,98}$`)

func ModelAllowedFor(model string, freeOnly bool) error {
	if !modelRe.MatchString(model) || len(model) > 100 {
		return fmt.Errorf("unreadable model %q for opencode (expected provider/model)", model)
	}
	if !freeOnly {
		return nil
	}
	provider, _, _ := strings.Cut(model, "/")
	if provider == FreeProvider && !freeModel(model) {
		return fmt.Errorf("model %q refused: only OpenRouter %s models and %s are allowed (key capped at $0)",
			model, freeSuffix, FreeRouter)
	}
	if provider == KiloProvider && !kiloFreeModel(model) {
		return fmt.Errorf("model %q refused: only Kilo %s models and %s are allowed (free tier only)",
			model, freeSuffix, KiloFreeRouter)
	}
	if provider == RequestyProvider && !requestyWhitelistedModel(model) {
		return fmt.Errorf("model %q refused: only the zero-cost Requesty whitelist models are allowed (free tier only)", model)
	}
	return nil
}

type verboseModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Cost *struct {
		Input  float64 `json:"input"`
		Output float64 `json:"output"`
	} `json:"cost"`
	Limit struct {
		Context int `json:"context"`
	} `json:"limit"`
	Capabilities struct {
		ToolCall bool `json:"toolcall"`
	} `json:"capabilities"`
}

// Stable order: the largest window first, then the identifier. A truncated output
// (incomplete trailing JSON) is an error.
func VerboseModels(output string) ([]contract.CatalogModel, error) {
	return VerboseModelsFor(FreeProvider, output, true)
}

// With freeOnly, the provider's zero-cost rule applies; OpenCode Zen goes by its
// announced cost alone.
func VerboseModelsFor(provider, output string, freeOnly bool) ([]contract.CatalogModel, error) {
	if provider == "" {
		provider = FreeProvider
	}
	zeroCost := freeOnly && (provider == FreeProvider || provider == KiloProvider ||
		provider == RequestyProvider || provider == KeylessProvider)
	var out []contract.CatalogModel
	seen := map[string]bool{}
	lines := strings.Split(output, "\n")
	for n := 0; n < len(lines); n++ {
		id := strings.TrimSpace(lines[n])
		if !strings.HasPrefix(id, provider+"/") || strings.ContainsAny(id, " {") {
			continue
		}
		block, end, closed := verboseBlock(lines, n)
		n = end
		var v verboseModel
		if !closed || json.Unmarshal([]byte(block), &v) != nil {
			if !closed || !hasNonBlankLine(lines[end+1:]) {
				return nil, fmt.Errorf("truncated output: incomplete JSON block for %s", id)
			}
			continue
		}
		if seen[id] || ModelAllowedFor(id, freeOnly) != nil || !v.usable(zeroCost) {
			continue
		}
		seen[id] = true
		out = append(out, v.catalogModel(id))
	}
	if last := lastNonBlankLine(lines); last != "" && last != "}" {
		return nil, fmt.Errorf("truncated output: listing does not end with a closed JSON block")
	}
	return widestFirst(out), nil
}

func verboseBlock(lines []string, start int) (string, int, bool) {
	var block strings.Builder
	end := start + 1
	for ; end < len(lines); end++ {
		block.WriteString(lines[end])
		block.WriteByte('\n')
		if strings.HasPrefix(lines[end], "}") {
			return block.String(), end, true
		}
	}
	return block.String(), end, false
}

func (model verboseModel) usable(zeroCost bool) bool {
	if !model.Capabilities.ToolCall {
		return false
	}
	return !zeroCost || model.Cost != nil && model.Cost.Input == 0 && model.Cost.Output == 0
}

func (model verboseModel) catalogModel(id string) contract.CatalogModel {
	window := model.Limit.Context
	if window < 0 || window > contract.MaxModelWindow {
		window = 0
	}
	label := strings.Join(strings.Fields(model.Name), " ")
	return contract.CatalogModel{ID: id,
		Label:  strings.TrimSpace(contract.Truncate(label, contract.MaxModelLabel)),
		Window: window}
}

func widestFirst(models []contract.CatalogModel) []contract.CatalogModel {
	sort.SliceStable(models, func(left, right int) bool {
		if models[left].Window != models[right].Window {
			return models[left].Window > models[right].Window
		}
		return models[left].ID < models[right].ID
	})
	if len(models) > contract.MaxModels {
		models = models[:contract.MaxModels]
	}
	if len(models) > 0 {
		models[0].Default = true
	}
	return models
}

// Reads the output of 1.x (verbose JSON objects) or 2.x (plain `provider/id` lines).
func ModelsFor(provider, output string, freeOnly bool) ([]contract.CatalogModel, error) {
	for _, l := range strings.Split(output, "\n") {
		if strings.TrimSpace(l) == "{" {
			return VerboseModelsFor(provider, output, freeOnly)
		}
	}
	return PlainModelsFor(provider, output, freeOnly), nil
}

// The 2.x listing announces no cost: with freeOnly the zero-cost rule goes by
// identifier (OpenCode Zen: ids ending in `-free`).
func PlainModelsFor(provider, output string, freeOnly bool) []contract.CatalogModel {
	if provider == "" {
		provider = KeylessProvider
	}
	var out []contract.CatalogModel
	seen := map[string]bool{}
	for _, raw := range strings.Split(output, "\n") {
		id := strings.TrimSpace(raw)
		if !strings.HasPrefix(id, provider+"/") || strings.ContainsAny(id, " \t{") || seen[id] || ModelAllowedFor(id, freeOnly) != nil {
			continue
		}
		if freeOnly && provider == KeylessProvider && !strings.HasSuffix(id, "-free") && !strings.HasSuffix(id, freeSuffix) {
			continue
		}
		seen[id] = true
		out = append(out, contract.CatalogModel{ID: id})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if len(out) > contract.MaxModels {
		out = out[:contract.MaxModels]
	}
	if len(out) > 0 {
		out[0].Default = true
	}
	return out
}

func hasNonBlankLine(lines []string) bool {
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			return true
		}
	}
	return false
}

func lastNonBlankLine(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if s := strings.TrimSpace(lines[i]); s != "" {
			return s
		}
	}
	return ""
}

// Stdout goes to a temporary file, not a pipe: OpenCode 1.19.6 (Bun) can exit 0
// before a pipe is drained, truncating the catalog (GH #436).
func readCLIModelsWithEnv(bin, provider string, env []string) (string, error) {
	if provider == "" {
		provider = KeylessProvider
	}
	// 2.x: `models` takes no option and lists every provider's `provider/id`.
	args := []string{"models", provider, "--verbose"}
	if ModernCLI(versionOf(bin)) {
		args = []string{"models"}
	}
	return readStdoutViaTempFile("", func(stdout *os.File) error {
		cmd, end := machine.CommandWithTimeout(60*time.Second, bin, args...)
		defer end()
		turnspine.HideWindow(cmd)
		cmd.Stdout = stdout
		if len(env) > 0 {
			cmd.Env = env
		}
		return cmd.Run()
	})
}

func (a *Agent) readCatalogOutput(bin, provider string, env []string) (string, error) {
	if a.readModels != nil {
		return a.readModels(bin, provider)
	}
	if a.readModelsWithEnv != nil {
		return a.readModelsWithEnv(bin, provider, env)
	}
	return "", nil
}

func readStdoutViaTempFile(tempDir string, run func(stdout *os.File) error) (string, error) {
	f, err := os.CreateTemp(tempDir, "opencode-models-*.out")
	if err != nil {
		return "", err
	}
	path := f.Name()
	defer os.Remove(path)

	runErr := run(f)
	closeErr := f.Close()
	if runErr != nil {
		return "", runErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	out, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// One cache per provider: accounts on different providers must not clobber each other.
type providerCatalogCache struct {
	output  string
	models  []contract.CatalogModel
	binary  string
	modTime time.Time
	triedAt time.Time
}

func (a *Agent) WireAccountProvider(provider string) {
	a.mmu.Lock()
	if provider != a.AccountProvider {
		a.AccountProvider = provider
		a.modelsRead = nil // another provider's catalogue must not serve as this one's
		a.modelsProvider = ""
	}
	a.mmu.Unlock()
}

func (a *Agent) catalogProvider() string {
	a.mmu.Lock()
	defer a.mmu.Unlock()
	if a.AccountProvider == "" {
		return KeylessProvider
	}
	return a.AccountProvider
}

func (a *Agent) configuredModels(prefix string, freeOnly bool) ([]contract.CatalogModel, bool) {
	list := contract.ConfModels(a.Conf)
	if list == nil {
		return nil, false
	}
	var kept []contract.CatalogModel
	for _, m := range list {
		if strings.HasPrefix(m.ID, prefix) && ModelAllowedFor(m.ID, freeOnly) == nil {
			kept = append(kept, m)
		}
	}
	return kept, true
}

func (a *Agent) CatalogModels() []contract.CatalogModel {
	if kept, ok := a.configuredModels("", true); ok {
		return kept
	}
	return a.CatalogModelsFor(a.catalogProvider())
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
	if kept, ok := a.configuredModels(normProvider+"/", spec.FreeOnly()); ok {
		return kept
	}
	return a.catalogModelsForAPI(normProvider, envVar, secret, spec.FreeOnly())
}

func (a *Agent) CatalogModelsFor(provider string) []contract.CatalogModel {
	return a.catalogFor(provider, true)
}

func (a *Agent) catalogFor(provider string, freeOnly bool) []contract.CatalogModel {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		provider = KeylessProvider
	}
	if kept, ok := a.configuredModels(provider+"/", freeOnly); ok {
		return kept
	}
	bin := a.binary("")
	var modTime time.Time
	if st, err := os.Stat(bin); bin != "" && err == nil {
		modTime = st.ModTime()
	}
	a.mmu.Lock()
	defer a.mmu.Unlock()
	if a.modelsByProvider == nil {
		a.modelsByProvider = map[string]*providerCatalogCache{}
	}
	entry := a.modelsByProvider[provider]
	if entry == nil {
		entry = &providerCatalogCache{}
		a.modelsByProvider[provider] = entry
	}
	triedAt := entry.triedAt
	if provider == a.modelsProvider && !a.modelsTriedAt.IsZero() && (triedAt.IsZero() || a.modelsTriedAt.Before(triedAt)) {
		triedAt = a.modelsTriedAt
	}
	changed := bin != entry.binary || !modTime.Equal(entry.modTime)
	freshEnough := len(entry.models) > 0 && !changed && time.Since(triedAt) < modelsFreshness
	if bin != "" && !freshEnough && (changed || time.Since(triedAt) >= modelsRetry) && (a.readModels != nil || a.readModelsWithEnv != nil) {
		baseEnv := stripEnvKeys(a.turnEnv(a.confEnv(), ""), a.managedAPIKeyEnvVars(), a.Goos == "windows")
		output, err := a.readCatalogOutput(bin, provider, baseEnv)
		var l []contract.CatalogModel
		var parseErr error
		if err == nil {
			l, parseErr = listedModels(provider, output)
		}
		if err == nil && parseErr == nil && len(l) > 0 {
			entry.output, entry.models = output, l
		} else if parseErr != nil {
			a.SpineJournal("models not re-read (opencode models: %v, for %s)", parseErr, provider)
		} else {
			a.SpineJournal("models not re-read (opencode models: %s, %d readable model(s) for %s)", turnspine.ExitCode(err), len(l), provider)
		}
		now := time.Now()
		entry.binary, entry.modTime, entry.triedAt = bin, modTime, now
		a.binaryModels, a.modelsModTime, a.modelsTriedAt, a.modelsProvider, a.modelsRead = bin, modTime, now, provider, entry.models
	}
	return entry.catalog(provider, freeOnly)
}

func listedModels(provider, output string) ([]contract.CatalogModel, error) {
	free, err := ModelsFor(provider, output, true)
	if err != nil {
		return nil, err
	}
	all, err := ModelsFor(provider, output, false)
	return append(free, all...), err
}

func (entry *providerCatalogCache) catalog(provider string, freeOnly bool) []contract.CatalogModel {
	models, err := ModelsFor(provider, entry.output, freeOnly)
	if err != nil {
		return nil
	}
	return models
}

func (a *Agent) defaultModelFor(provider string) string {
	var l []contract.CatalogModel
	if provider == "" {
		l = a.CatalogModels()
	} else {
		l = a.CatalogModelsFor(provider)
	}
	return defaultModelFrom(l)
}

func defaultModelFrom(l []contract.CatalogModel) string {
	for _, m := range l {
		if m.Default {
			return m.ID
		}
	}
	if len(l) > 0 {
		return l[0].ID
	}
	return ""
}

func (a *Agent) windowOf(model string) int {
	if model == "" {
		return 0
	}
	if c := contract.ConfModels(a.Conf); c != nil {
		for _, m := range c {
			if m.ID == model {
				return m.Window
			}
		}
	}
	a.mmu.Lock()
	defer a.mmu.Unlock()
	if prov, _, ok := strings.Cut(model, "/"); ok {
		if entry := a.modelsByProvider[prov]; entry != nil {
			for _, m := range entry.models {
				if m.ID == model {
					return m.Window
				}
			}
		}
		if entry := a.apiModelsByProvider[prov]; entry != nil {
			for _, m := range entry.models {
				if m.ID == model {
					return m.Window
				}
			}
		}
	}
	for _, entry := range a.modelsByProvider {
		for _, m := range entry.models {
			if m.ID == model {
				return m.Window
			}
		}
	}
	for _, m := range a.modelsRead {
		if m.ID == model {
			return m.Window
		}
	}
	return 0
}
