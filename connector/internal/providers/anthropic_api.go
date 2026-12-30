package providers

import (
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

const anthropicAPIKeyDefaultRel = "anthropic-api.key"

var _ contract.AccountSecretProvider = (*Anthropic)(nil)

func newAnthropic(conf *config.AccountConfig) *Anthropic {
	return &Anthropic{conf: conf, home: machine.PersonalFolder()}
}

func AnthropicAPIKeyFingerprint(rawKey string) string {
	return apiKeyFingerprint("anthropic", rawKey)
}

func keysOnlySection(conf *config.AccountConfig) bool {
	namesKeys := conf.KeyFile != "" || len(conf.KeyFiles) > 0 || len(conf.Endpoints) > 0
	return namesKeys && conf.Credentials == "" && conf.Config == "" && conf.URL == ""
}

func (a *Anthropic) apiAccounts() apiAccountStore {
	return apiAccountStore{
		provider: "anthropic", vendor: "Anthropic", defaultRel: anthropicAPIKeyDefaultRel,
		conf: a.conf, home: a.home, cache: &a.keyCache,
	}
}

func (a *Anthropic) apiMachineAccounts() []contract.LocalAccount {
	store := a.apiAccounts()
	store.sectionNamesKey = a.conf != nil && keysOnlySection(a.conf)
	return store.machineAccounts()
}

func (a *Anthropic) HasAPIAccounts() bool {
	return len(a.apiAccounts().entries()) > 0
}

func (a *Anthropic) ResolveAccountSecret(accountKey string) (contract.AccountSecret, error) {
	return a.apiAccounts().resolve(accountKey)
}
