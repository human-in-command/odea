package dsh

import (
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
		return a.sessionEnv(base, role, access.Provider, access.AccountKey, access.AccountType, sup...)
	}
	variable, err := a.leasedKeyVariable(access)
	if err != nil {
		return nil, err
	}
	known := keyEnvVars(func(string) bool { return true })
	env := turnspine.WithLeasedKey(a.turnEnv(base, role, sup...), a.Goos, known, variable, lease.Secret)
	return a.routeEnv(env, access.Provider)
}

func (a *Agent) leasedKeyVariable(access contract.AccountAccess) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(access.Provider))
	variables := routeEnvVars[provider]
	if len(variables) == 0 {
		return "", &contract.CredentialRefusal{Reason: "API key unavailable: dsh takes no key for provider " + provider}
	}
	if a.readRoutes != nil && a.readRoutes()[provider] {
		return "", &contract.CredentialRefusal{
			Reason: "API key not used: dsh has its own route for " + provider + " on this machine and would bill it instead; remove it there",
		}
	}
	return variables[0], nil
}
