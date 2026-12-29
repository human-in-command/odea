package pi

import (
	"fmt"
	"os"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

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

func (a *Agent) hasManagedAPIAccount(provider string) bool {
	a.Mu.Lock()
	hasProvider := a.hasAPIAccounts
	a.Mu.Unlock()
	if hasProvider == nil {
		return false
	}
	return hasProvider(strings.ToLower(strings.TrimSpace(provider)))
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
			Reason: fmt.Sprintf("authentication required: provider %s has no API key environment variable in pi", normProvider),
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
	drop := a.managedAPIKeyEnvVars()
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
	if !isAPIAccountType(accountType) {
		return env, nil
	}
	envVar, secret, err := a.resolveAPISecret(provider, accountKey)
	if err != nil {
		return nil, err
	}
	return setEnvKey(env, envVar, secret.Reveal(), caseInsensitive), nil
}

func (a *Agent) allModelsForAPI(provider, envVar string, secret contract.AccountSecret) []verboseModel {
	bin := a.binary("")
	if bin == "" {
		return nil
	}
	var modTime time.Time
	if info, err := os.Stat(bin); err == nil {
		modTime = info.ModTime()
	}
	normProvider := strings.ToLower(strings.TrimSpace(provider))
	a.mmu.Lock()
	if a.apiCache == nil {
		a.apiCache = map[string]*modelsCache{}
	}
	cached := a.apiCache[normProvider]
	if cached == nil {
		cached = &modelsCache{}
		a.apiCache[normProvider] = cached
	}
	if cached.binary == bin && cached.modTime.Equal(modTime) && time.Since(cached.triedAt) < modelsFreshness && cached.ok {
		models := cached.models
		a.mmu.Unlock()
		return models
	}
	if cached.binary == bin && cached.modTime.Equal(modTime) && time.Since(cached.triedAt) < modelsRetry && !cached.ok {
		a.mmu.Unlock()
		return nil
	}
	if cached.querying {
		models := cached.models
		a.mmu.Unlock()
		return models
	}
	cached.querying = true
	a.mmu.Unlock()

	caseInsensitive := a.Goos == "windows"
	baseEnv := stripEnvKeys(a.turnEnv(a.confEnv(), ""), a.managedAPIKeyEnvVars(), caseInsensitive)
	queryEnv := setEnvKey(baseEnv, envVar, secret.Reveal(), caseInsensitive)
	models, err := a.queryModels(bin, queryEnv)

	a.mmu.Lock()
	a.apiCache[normProvider] = &modelsCache{
		binary:  bin,
		modTime: modTime,
		triedAt: time.Now(),
		models:  models,
		ok:      err == nil,
	}
	a.mmu.Unlock()
	return models
}
