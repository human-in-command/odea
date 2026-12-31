package opencode

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

func (a *Agent) accessEnv(
	base map[string]string,
	role string,
	access contract.AccountAccess,
	lease contract.LeasedCredential,
	sup ...[2]string,
) ([]string, error) {
	if !access.OdeaManaged() {
		return a.turnSessionEnv(base, role, access.Provider, access.AccountKey, access.AccountType, sup...)
	}
	env := turnspine.TurnEnv(&a.Core, base, role, sup...)
	variable, err := a.leasedKeyVariable(access, env)
	if err != nil {
		return nil, err
	}
	return turnspine.WithLeasedKey(env, a.Goos, slices.Collect(maps.Keys(thirdPartyAPIKeyEnvVars)), variable, lease.Secret), nil
}

func (a *Agent) leasedKeyVariable(access contract.AccountAccess, env []string) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(access.Provider))
	variable := providerEnvVars[provider]
	if variable == "" {
		return "", &contract.CredentialRefusal{Reason: "API key unavailable: opencode takes no key for provider " + provider}
	}
	if a.keepsOwnCredential(provider, env) {
		return "", &contract.CredentialRefusal{
			Reason: "API key not used: opencode keeps its own credential for " + provider + " on this machine and would bill it instead; remove it there",
		}
	}
	return variable, nil
}

func (a *Agent) keepsOwnCredential(provider string, env []string) bool {
	if a.Home == "" {
		return false
	}
	dataHome := filepath.Join(a.Home, ".local", "share")
	configHome := filepath.Join(a.Home, ".config")
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		switch {
		case value == "":
		case name == "XDG_DATA_HOME":
			dataHome = value
		case name == "XDG_CONFIG_HOME":
			configHome = value
		}
	}
	var stored map[string]json.RawMessage
	if raw, err := os.ReadFile(filepath.Join(dataHome, "opencode", "auth.json")); err == nil && json.Unmarshal(raw, &stored) == nil {
		if _, found := stored[provider]; found {
			return true
		}
	}
	var config struct {
		Provider map[string]struct {
			Options struct {
				APIKey string `json:"apiKey"`
			} `json:"options"`
		} `json:"provider"`
	}
	raw, err := os.ReadFile(filepath.Join(configHome, "opencode", "opencode.json"))
	return err == nil && json.Unmarshal(raw, &config) == nil && config.Provider[provider].Options.APIKey != ""
}

func (a *Agent) managedCatalog(spec contract.AccountCatalogSpec) []contract.CatalogModel {
	provider := strings.ToLower(strings.TrimSpace(spec.Provider))
	variable := providerEnvVars[provider]
	if variable == "" {
		return nil
	}
	if kept, ok := a.configuredModels(provider+"/", spec.FreeOnly()); ok {
		return kept
	}
	return a.catalogModelsForAPI(provider, variable, contract.CatalogPlaceholderSecret(), spec.FreeOnly())
}
