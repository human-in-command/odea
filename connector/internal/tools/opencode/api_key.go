package opencode

import (
	"fmt"
	"os"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

var providerEnvVars = map[string]string{
	"google":     "GOOGLE_GENERATIVE_AI_API_KEY",
	"anthropic":  "ANTHROPIC_API_KEY",
	"openrouter": "OPENROUTER_API_KEY",
	"kilo":       "KILO_API_KEY",
	"requesty":   "REQUESTY_API_KEY",
}

var providerExtraEnvVars = map[string][]string{
	"google":    {"GOOGLE_GENERATIVE_AI_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY"},
	"anthropic": {"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"},
}

var thirdPartyAPIKeyEnvVars = map[string]bool{
	"OPENROUTER_API_KEY":           true,
	"KILO_API_KEY":                 true,
	"REQUESTY_API_KEY":             true,
	"ANTHROPIC_API_KEY":            true,
	"ANTHROPIC_AUTH_TOKEN":         true,
	"OPENAI_API_KEY":               true,
	"GEMINI_API_KEY":               true,
	"GOOGLE_API_KEY":               true,
	"GOOGLE_GENERATIVE_AI_API_KEY": true,
	"MISTRAL_API_KEY":              true,
	"XAI_API_KEY":                  true,
	"GROQ_API_KEY":                 true,
	"DEEPSEEK_API_KEY":             true,
}

func isAPIAccountType(accountType string) bool {
	return strings.EqualFold(strings.TrimSpace(accountType), string(apiv3.ToolAccountTypeAPI))
}

func (a *Agent) WireAccountSecrets(
	resolve func(provider, accountKey string) (contract.AccountSecret, error),
	hasProvider func(provider string) bool,
) {
	a.Mu.Lock()
	a.resolveSecret = resolve
	a.hasAPIAccounts = hasProvider
	a.Mu.Unlock()
}

func (a *Agent) managedAPIKeyEnvVars() map[string]bool {
	a.Mu.Lock()
	hasProvider := a.hasAPIAccounts
	a.Mu.Unlock()
	if hasProvider == nil {
		return nil
	}
	drop := map[string]bool{}
	for prov, envName := range providerEnvVars {
		if hasProvider(prov) {
			drop[envName] = true
			for _, extra := range providerExtraEnvVars[prov] {
				drop[extra] = true
			}
		}
	}
	if len(drop) == 0 {
		return nil
	}
	return drop
}

func (a *Agent) resolveAPISecret(provider, accountKey string) (string, contract.AccountSecret, error) {
	normProvider := strings.ToLower(strings.TrimSpace(provider))
	trimmedKey := strings.TrimSpace(accountKey)
	if normProvider == "" {
		return "", contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnknownAccount,
			Reason: "authentication required: API-key launch requires a provider",
		}
	}
	envVar := providerEnvVars[normProvider]
	if envVar == "" {
		return "", contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnknownAccount,
			Reason: fmt.Sprintf("authentication required: provider %s has no API key environment variable in opencode", normProvider),
		}
	}
	if trimmedKey == "" {
		return "", contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnknownAccount,
			Reason: fmt.Sprintf("authentication required: API-key session for %s requires account_key", normProvider),
		}
	}
	a.Mu.Lock()
	resolve := a.resolveSecret
	a.Mu.Unlock()
	if resolve == nil {
		return "", contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretMissing,
			Reason: fmt.Sprintf("authentication required: API key resolver is not configured for %s", normProvider),
		}
	}
	secret, err := resolve(normProvider, trimmedKey)
	if err != nil {
		return "", contract.AccountSecret{}, err
	}
	if secret.Empty() {
		return "", contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretMissing,
			Reason: fmt.Sprintf("authentication required: API key for %s is empty", normProvider),
		}
	}
	return envVar, secret, nil
}

func envKeyMatches(key string, drop map[string]bool, caseInsensitive bool) bool {
	if !caseInsensitive {
		return drop[key]
	}
	for target := range drop {
		if strings.EqualFold(key, target) {
			return true
		}
	}
	return false
}

func stripEnvKeys(env []string, drop map[string]bool, caseInsensitive bool) []string {
	if len(drop) == 0 {
		return env
	}
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if envKeyMatches(key, drop, caseInsensitive) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func setEnvKey(env []string, key, value string, caseInsensitive bool) []string {
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, entry := range env {
		existingKey, _, _ := strings.Cut(entry, "=")
		same := existingKey == key
		if caseInsensitive {
			same = strings.EqualFold(existingKey, key)
		}
		if same {
			if !replaced {
				out = append(out, key+"="+value)
				replaced = true
			}
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, key+"="+value)
	}
	return out
}

func (a *Agent) turnSessionEnv(
	baseExtra map[string]string,
	role, provider, accountKey, accountType string,
	sup ...[2]string,
) ([]string, error) {
	caseInsensitive := a.Goos == "windows"
	isAPI := isAPIAccountType(accountType)
	drop := a.managedAPIKeyEnvVars()
	if isAPI {
		merged := make(map[string]bool, len(drop)+len(thirdPartyAPIKeyEnvVars))
		for key := range drop {
			merged[key] = true
		}
		for key := range thirdPartyAPIKeyEnvVars {
			merged[key] = true
		}
		drop = merged
	}
	var cleanExtra map[string]string
	if len(baseExtra) > 0 {
		cleanExtra = make(map[string]string, len(baseExtra))
		for key, val := range baseExtra {
			if envKeyMatches(key, drop, caseInsensitive) {
				continue
			}
			cleanExtra[key] = val
		}
	}
	env := turnspine.TurnEnv(&a.Core, cleanExtra, role, sup...)
	env = stripEnvKeys(env, drop, caseInsensitive)
	if !isAPI {
		return env, nil
	}
	envVar, secret, err := a.resolveAPISecret(provider, accountKey)
	if err != nil {
		return nil, err
	}
	return setEnvKey(env, envVar, secret.Reveal(), caseInsensitive), nil
}

func (a *Agent) catalogModelsForAPI(provider, envVar string, secret contract.AccountSecret, freeOnly bool) []contract.CatalogModel {
	bin := a.binary("")
	if bin == "" {
		return nil
	}
	stamp, hasBin := machine.StampBinary(bin)
	drv := a.driverForBinary(bin)
	normProvider := strings.ToLower(strings.TrimSpace(provider))
	a.mmu.Lock()
	defer a.mmu.Unlock()
	if a.apiModelsByProvider == nil {
		a.apiModelsByProvider = map[string]*providerCatalogCache{}
	}
	entry := a.apiModelsByProvider[normProvider]
	if entry == nil {
		entry = &providerCatalogCache{}
		a.apiModelsByProvider[normProvider] = entry
	}
	changed := hasBin != entry.hasBin || !stamp.Equal(entry.stamp) || entry.major != drv.Major()
	freshEnough := len(entry.models) > 0 && !changed && time.Since(entry.triedAt) < modelsFreshness
	if !freshEnough && (changed || time.Since(entry.triedAt) >= modelsRetry) && a.hasCatalogReader() {
		caseInsensitive := a.Goos == "windows"
		drop := make(map[string]bool, len(thirdPartyAPIKeyEnvVars))
		for key := range thirdPartyAPIKeyEnvVars {
			drop[key] = true
		}
		for key := range a.managedAPIKeyEnvVars() {
			drop[key] = true
		}
		baseEnv := stripEnvKeys(a.turnEnv(a.confEnv(), ""), drop, caseInsensitive)
		queryEnv := setEnvKey(baseEnv, envVar, secret.Reveal(), caseInsensitive)
		output, err := a.readCatalogOutput(bin, normProvider, queryEnv, drv)
		var parsedModels []contract.CatalogModel
		var parseErr error
		if err == nil {
			parsedModels, parseErr = listedModels(drv, normProvider, output)
		}
		if err == nil && parseErr == nil && len(parsedModels) > 0 {
			entry.output, entry.models = output, parsedModels
		} else if parseErr != nil {
			a.SpineJournal("models not re-read (opencode models: %v, for %s)", parseErr, normProvider)
		} else {
			a.SpineJournal("models not re-read (opencode models: %s, %d readable model(s) for %s)", turnspine.ExitCode(err), len(parsedModels), normProvider)
		}
		entry.stamp, entry.hasBin, entry.major, entry.triedAt = stamp, hasBin, drv.Major(), time.Now()
	}
	return entry.catalog(normProvider, freeOnly)
}

func (a *Agent) maskConvSecrets(c *conversation, text string) string {
	if text == "" || c == nil || !isAPIAccountType(c.SpineAccountType()) {
		return text
	}
	_, secret, err := a.resolveAPISecret(c.SpineProvider(), c.SpineAccountKey())
	if err != nil {
		return text
	}
	return maskSecret(text, secret.Reveal())
}

func relayMaskedSecrets(pw string) []string {
	var secrets []string
	if pw != "" {
		secrets = append(secrets, pw)
	}
	for _, envName := range providerEnvVars {
		if val := strings.TrimSpace(os.Getenv(envName)); val != "" {
			secrets = append(secrets, val)
		}
	}
	return secrets
}
