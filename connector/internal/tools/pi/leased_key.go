package pi

import (
	"maps"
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
	variable, err := a.leasedKeyVariable(access)
	if err != nil {
		return nil, err
	}
	env := turnspine.TurnEnv(&a.Core, base, role, sup...)
	return turnspine.WithLeasedKey(env, a.Goos, slices.Collect(maps.Values(providerEnvVars)), variable, lease.Secret), nil
}

func (a *Agent) leasedKeyVariable(access contract.AccountAccess) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(access.Provider))
	variable := providerEnvVars[provider]
	if variable == "" {
		return "", &contract.CredentialRefusal{Reason: "API key unavailable: pi takes no key for provider " + provider}
	}
	if a.readAuth != nil && a.readAuth()[provider] {
		return "", &contract.CredentialRefusal{
			Reason: "API key not used: pi keeps its own credential for " + provider + " on this machine and would bill it instead; remove it there",
		}
	}
	return variable, nil
}

func (a *Agent) managedCatalog(spec contract.AccountCatalogSpec) []contract.CatalogModel {
	provider := strings.ToLower(strings.TrimSpace(spec.Provider))
	variable := providerEnvVars[provider]
	if variable == "" {
		return nil
	}
	if kept, ok := a.configuredModels(provider, spec.FreeOnly()); ok {
		return kept
	}
	return filterCatalogModels(provider, a.allModelsForAPI(provider, variable, contract.CatalogPlaceholderSecret()), spec.FreeOnly())
}
