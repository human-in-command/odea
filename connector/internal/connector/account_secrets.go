package connector

import (
	"strings"

	"odea/connector/internal/contract"
)

func wireAccountSecrets(toolList []contract.Tool, providerList []contract.Provider) {
	resolve := func(providerName, accountKey string) (contract.AccountSecret, error) {
		return resolveProviderSecret(providerList, providerName, accountKey)
	}
	hasProvider := func(providerName string) bool {
		return hasProviderAPIAccounts(providerList, providerName)
	}
	for _, tool := range toolList {
		if consumer, ok := tool.(contract.AccountSecretConsumer); ok {
			consumer.WireAccountSecrets(resolve, hasProvider)
		}
	}
}

func resolveProviderSecret(providerList []contract.Provider, providerName, accountKey string) (contract.AccountSecret, error) {
	want := strings.ToLower(strings.TrimSpace(providerName))
	for _, prov := range providerList {
		if !strings.EqualFold(strings.TrimSpace(prov.Name()), want) {
			continue
		}
		if secretProv, ok := prov.(contract.AccountSecretProvider); ok {
			return secretProv.ResolveAccountSecret(accountKey)
		}
	}
	return contract.AccountSecret{}, &contract.AccountSecretError{
		Code:   contract.SecretUnknownAccount,
		Reason: "authentication required: no API key provider registered for requested account",
	}
}

func hasProviderAPIAccounts(providerList []contract.Provider, providerName string) bool {
	want := strings.ToLower(strings.TrimSpace(providerName))
	for _, prov := range providerList {
		if !strings.EqualFold(strings.TrimSpace(prov.Name()), want) {
			continue
		}
		if secretProv, ok := prov.(contract.AccountSecretProvider); ok && secretProv.HasAPIAccounts() {
			return true
		}
	}
	return false
}
