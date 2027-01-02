package opencode

// OpenRouter refuses a paid model on this machine's $0-capped key (HTTP 403,
// "Key limit exceeded"): the guard refuses it before any spawn. Kilo and
// Requesty follow the same rule (see ZeroCostModel).

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/opencode/driver"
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

// Stable order: the largest window first, then the identifier. A truncated output
// (incomplete trailing JSON) is an error.
func VerboseModels(output string) ([]contract.CatalogModel, error) {
	return VerboseModelsFor(FreeProvider, output, true)
}

func VerboseModelsFor(provider, output string, freeOnly bool) ([]contract.CatalogModel, error) {
	return driverByMajor("1").ParseModels(provider, output, freeOnly, ModelAllowedFor)
}

func PlainModelsFor(provider, output string, freeOnly bool) []contract.CatalogModel {
	models, _ := driverByMajor("2").ParseModels(provider, output, freeOnly, ModelAllowedFor)
	return models
}

// Reads the output of 1.x (verbose JSON objects) or 2.x (plain `provider/id` lines).
func ModelsFor(provider, output string, freeOnly bool) ([]contract.CatalogModel, error) {
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == "{" {
			return VerboseModelsFor(provider, output, freeOnly)
		}
	}
	return PlainModelsFor(provider, output, freeOnly), nil
}

// Stdout goes to a temporary file, not a pipe: OpenCode (Bun) can exit 0 before
// a pipe is drained, truncating the catalog (GH #436).
func readCLIModelsForDriver(bin, provider string, env []string, drv driver.Driver) (string, error) {
	if provider == "" {
		provider = KeylessProvider
	}
	if drv == nil {
		drv = driverByMajor("1")
	}
	args := drv.ModelsArgs(provider)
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

func (a *Agent) hasCatalogReader() bool {
	return a.readModels != nil || a.readModelsWithEnv != nil || a.readModelsWithDriver != nil
}

func (a *Agent) readCatalogOutput(bin, provider string, env []string, drv driver.Driver) (string, error) {
	if a.readModels != nil {
		return a.readModels(bin, provider)
	}
	if a.readModelsWithEnv != nil {
		return a.readModelsWithEnv(bin, provider, env)
	}
	if a.readModelsWithDriver != nil {
		return a.readModelsWithDriver(bin, provider, env, drv)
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
	major   string
	stamp   machine.BinaryStamp
	hasBin  bool
	triedAt time.Time
}

func (a *Agent) RefreshModels() {
	a.mmu.Lock()
	a.modelsRead = nil
	a.modelsByProvider = nil
	a.apiModelsByProvider = nil
	a.modelsTriedAt = time.Time{}
	a.modelsProvider = ""
	a.mmu.Unlock()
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
	stamp, hasBin := machine.StampBinary(bin)
	drv := a.driverForBinary(bin)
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
	changed := hasBin != entry.hasBin || !stamp.Equal(entry.stamp) || entry.major != drv.Major()
	freshEnough := len(entry.models) > 0 && !changed && time.Since(triedAt) < modelsFreshness
	if bin != "" && !freshEnough && (changed || time.Since(triedAt) >= modelsRetry) && a.hasCatalogReader() {
		baseEnv := stripEnvKeys(a.turnEnv(a.confEnv(), ""), a.managedAPIKeyEnvVars(), a.Goos == "windows")
		output, err := a.readCatalogOutput(bin, provider, baseEnv, drv)
		var l []contract.CatalogModel
		var parseErr error
		if err == nil {
			l, parseErr = listedModels(drv, provider, output)
		}
		if err == nil && parseErr == nil && len(l) > 0 {
			entry.output, entry.models = output, l
		} else if parseErr != nil {
			a.SpineJournal("models not re-read (opencode models: %v, for %s)", parseErr, provider)
		} else {
			a.SpineJournal("models not re-read (opencode models: %s, %d readable model(s) for %s)", turnspine.ExitCode(err), len(l), provider)
		}
		now := time.Now()
		entry.stamp, entry.hasBin, entry.major, entry.triedAt = stamp, hasBin, drv.Major(), now
		a.binaryModels, a.modelsModTime, a.modelsTriedAt, a.modelsProvider, a.modelsRead = bin, stamp.ModTime, now, provider, entry.models
	}
	return entry.catalog(provider, freeOnly)
}

func listedModels(drv driver.Driver, provider, output string) ([]contract.CatalogModel, error) {
	free, err := drv.ParseModels(provider, output, true, ModelAllowedFor)
	if err != nil {
		return nil, err
	}
	all, err := drv.ParseModels(provider, output, false, ModelAllowedFor)
	return append(free, all...), err
}

func (entry *providerCatalogCache) catalog(provider string, freeOnly bool) []contract.CatalogModel {
	if entry.major != "" {
		models, err := driverByMajor(entry.major).ParseModels(provider, entry.output, freeOnly, ModelAllowedFor)
		if err != nil {
			return nil
		}
		return models
	}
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
