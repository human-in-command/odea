package providers

import (
	"odea/connector/internal/contract"
	"odea/shared/keyfingerprint"
)

var (
	_ contract.EntrustsKey = (*Anthropic)(nil)
	_ contract.EntrustsKey = (*Google)(nil)
	_ contract.EntrustsKey = (*OpenRouter)(nil)
	_ contract.EntrustsKey = (*Mistral)(nil)
)

func (a *Anthropic) EntrustableKey(accountKey string) (contract.AccountSecret, error) {
	return a.ResolveAccountSecret(accountKey)
}

func (g *Google) EntrustableKey(accountKey string) (contract.AccountSecret, error) {
	return g.ResolveAccountSecret(accountKey)
}

func (o *OpenRouter) EntrustableKey(accountKey string) (contract.AccountSecret, error) {
	return keyOfIdentity("openrouter", accountKey, o.credential().Value.Reveal())
}

func (m *Mistral) EntrustableKey(accountKey string) (contract.AccountSecret, error) {
	return keyOfIdentity("mistral", accountKey, m.credential().Value.Reveal())
}

func keyOfIdentity(provider, accountKey, key string) (contract.AccountSecret, error) {
	identity, ok := keyfingerprint.Identity(provider, key)
	switch {
	case !ok:
		return contract.AccountSecret{}, &contract.AccountSecretError{Code: contract.SecretUnreadable, Reason: "API key unreadable on this machine"}
	case identity != accountKey:
		return contract.AccountSecret{}, &contract.AccountSecretError{Code: contract.SecretMismatch, Reason: "the API key on this machine is no longer the declared one"}
	}
	return contract.NewAccountSecret(key), nil
}
