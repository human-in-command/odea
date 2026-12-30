package opencode

// The model catalog and the zero-cost rule.
//
// The OpenRouter account of this machine is a key capped at $0: a paid model is
// refused by OpenRouter itself (HTTP 403, "Key limit exceeded"). The connector
// adds its own guard so that a spawn never even asks for one: an `openrouter/…`
// identifier must be a `:free` variant or the Free Models Router (FreeRouter),
// at spawn and on each turn. The guard is keyed by the model's provider,
// whatever account this installation draws on. The Kilo Gateway account is
// held to the same rule: a `kilo/…` identifier must be a `:free` variant or
// the Kilo free auto-router (KiloFreeRouter), and a paid Kilo model is never
// offered, whatever cost its `:free` name advertises. Requesty is held to
// its zero-cost whitelist (RequestyWhitelist): any other `requesty/…`
// identifier is refused, whatever cost it advertises.
//
// The catalog is read from `opencode models <provider> --verbose` (measured on
// 1.19.6), the provider wired by the connector from the account this
// installation draws on (default: KeylessProvider): for each model, a line
// `provider/<id>` followed by its JSON object (`cost`, `limit.context`,
// `capabilities.toolcall`). For the zero-cost and Kilo providers only the
// `:free` models and the free router, all at zero announced cost, are
// offered (Requesty: only its whitelist, at zero cost). The machine
// configuration (`modeles`) replaces the CLI catalogue when it is set.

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
	// FreeProvider: the provider whose models must be free (see freeModel).
	FreeProvider = "openrouter"
	freeSuffix   = ":free"
	// KeylessProvider: the provider OpenCode serves without any account
	// (OpenCode Zen). It is what the catalog and a spawn fall back to when the
	// connector wires no account's provider, and then only its models at zero
	// announced cost are read.
	KeylessProvider = "opencode"
	// FreeRouter: OpenRouter's Free Models Router, an exact identifier (it ends
	// with "/free", not with the suffix). Each request goes to a free model
	// available at call time, so a level given to it does not go stale as one
	// given to a `:free` model does when that model leaves the free tier.
	FreeRouter = FreeProvider + "/" + FreeProvider + "/free"
	// KiloProvider: Kilo Gateway, served by OpenCode under this provider. Its
	// account is free-tier only (see kiloFreeModel).
	KiloProvider = "kilo"
	// KiloFreeRouter: Kilo's free auto-router, an exact identifier like
	// FreeRouter (`kilo/kilo-auto/free`).
	KiloFreeRouter = KiloProvider + "/kilo-auto/free"
	// RequestyProvider: Requesty, served by OpenCode under this provider.
	// Its account is free-tier only (see requestyWhitelistedModel).
	RequestyProvider = "requesty"

	modelsFreshness = 6 * time.Hour
	modelsRetry     = 5 * time.Minute
)

// freeModel reports whether id is what the zero-cost account may ask of
// OpenRouter: a `:free` variant, or the Free Models Router.
func freeModel(id string) bool {
	return strings.HasSuffix(id, freeSuffix) || id == FreeRouter
}

// ZeroCostModel reports whether model is what a zero-cost Odea account of
// provider may be launched on, for any tool served by that provider:
// OpenRouter — a `:free` variant or the Free Models Router; Kilo Gateway — a
// `:free` variant or the free auto-router; Requesty — its zero-cost whitelist.
// Any other provider: true.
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

// kiloFreeModel reports whether id is what the free Kilo Gateway account may
// ask of Kilo: a `:free` variant, or the Kilo free auto-router.
func kiloFreeModel(id string) bool {
	return strings.HasSuffix(id, freeSuffix) || id == KiloFreeRouter
}

// RequestyWhitelist: the zero-cost models the free Requesty account may
// ask of Requesty, mirroring `provider.requesty.whitelist` in the machine's
// OpenCode configuration (see the Requesty provider in
// internal/providers). Full identifiers, lowercased.
var RequestyWhitelist = map[string]bool{
	RequestyProvider + "/google/gemma-4-31b-it":                         true,
	RequestyProvider + "/nvidia/nemotron-3-ultra-550b-a55b":             true,
	RequestyProvider + "/nvidia/nemotron-3.5-lightning-30b-a3b":         true,
	RequestyProvider + "/nvidia/nemotron-3-nano-omni-30b-a3b-reasoning": true,
}

// requestyWhitelistedModel reports whether id is on the Requesty whitelist.
func requestyWhitelistedModel(id string) bool {
	return RequestyWhitelist[strings.ToLower(id)]
}

// modelRe: `provider/model`, as `--model` takes it (the model may itself carry
// slashes and a `:variant`).
var modelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}/[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,98}$`)

// ModelAllowedFor (pure): nil if the model can be asked of OpenCode —
// readable, and, with `freeOnly`, within the zero-cost rule of its provider.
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

// verboseModel: what the catalog keeps of a model's JSON object.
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

// VerboseModels (pure): the free OpenRouter models of `opencode models
// openrouter --verbose` — `:free` or the router, zero cost, able to call tools
// — in a stable order (the largest window first, then the identifier),
// contract.MaxModels at most. The default is the first one. An error is
// returned when the output is truncated (incomplete trailing JSON block).
func VerboseModels(output string) ([]contract.CatalogModel, error) {
	return VerboseModelsFor(FreeProvider, output, true)
}

// VerboseModelsFor (pure): the models of one provider in
// `opencode models <provider> --verbose`, able to call tools, in the same
// stable order, contract.MaxModels at most; the default is the first. With
// `freeOnly`, the zero-cost rule of the provider applies, at zero announced
// cost (OpenCode Zen: the announced cost alone).
// Returns an error if the output is truncated.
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

// ModelsFor (pure): the models of one provider in the output of `opencode
// models`, whichever CLI wrote it: the verbose listing of 1.x (JSON objects), or
// the plain `provider/id` lines of 2.x.
func ModelsFor(provider, output string, freeOnly bool) ([]contract.CatalogModel, error) {
	for _, l := range strings.Split(output, "\n") {
		if strings.TrimSpace(l) == "{" {
			return VerboseModelsFor(provider, output, freeOnly)
		}
	}
	return PlainModelsFor(provider, output, freeOnly), nil
}

// PlainModelsFor (pure): the models of one provider in the plain listing of
// 2.x, which announces neither cost, window nor capabilities: with `freeOnly`
// the zero-cost rule goes by identifier, OpenCode Zen keeping the identifiers
// ending in `-free`. Stable order (identifier), contract.MaxModels at most.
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

// readCLIModels: `<binary> models <provider> --verbose`, its standard output.
// Stdout is written to a temporary file rather than a pipe: with OpenCode
// 1.19.6 (Bun), the process can exit 0 before a pipe is drained, truncating
// the end of the catalog (GH #436).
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

// providerCatalogCache holds the cached CLI catalog for a single provider so
// multiple accounts on different providers never clobber each other.
type providerCatalogCache struct {
	output  string
	models  []contract.CatalogModel
	binary  string
	modTime time.Time
	triedAt time.Time
}

// WireAccountProvider (contract.AccountProvider): the provider of the account
// this installation draws on, wired by the connector before the catalogue is
// read. "" (no unique account known) reads the KeylessProvider catalogue.
func (a *Agent) WireAccountProvider(provider string) {
	a.mmu.Lock()
	if provider != a.AccountProvider {
		a.AccountProvider = provider
		a.modelsRead = nil // another provider's catalogue must not serve as this one's
		a.modelsProvider = ""
	}
	a.mmu.Unlock()
}

// catalogProvider: the provider whose catalogue is read now.
func (a *Agent) catalogProvider() string {
	a.mmu.Lock()
	defer a.mmu.Unlock()
	if a.AccountProvider == "" {
		return KeylessProvider
	}
	return a.AccountProvider
}

// configuredModels: the entries of the machine configuration allowed to the
// account and starting with `prefix`; false when none is configured.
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

// CatalogModels: contract.ModelCatalog. The machine configuration first, then the CLI catalogue of the wired
// provider (cached per provider).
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

// CatalogModelsFor: the zero-cost catalogue of one provider.
func (a *Agent) CatalogModelsFor(provider string) []contract.CatalogModel {
	return a.catalogFor(provider, true)
}

// catalogFor: one CLI reading per provider, filtered for each account.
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
	// Honor tests that adjust a.modelsTriedAt directly for the active provider.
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

// listedModels: every model of a reading, whoever may ask for it.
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

// windowOf: the context window the catalog gives for a model, 0 if unknown.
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
