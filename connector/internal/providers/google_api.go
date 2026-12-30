package providers

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const googleAPIKeyDefaultRel = "google-api.key"

var _ contract.AccountSecretProvider = (*Google)(nil)

func GoogleAPIKeyFingerprint(rawKey string) string {
	return apiKeyFingerprint("google", rawKey)
}

func (g *Google) apiKeys() apiKeyAccounts {
	return apiKeyAccounts{
		provider: "google", vendor: "Google", defaultRel: googleAPIKeyDefaultRel,
		conf: g.conf, sectionNamesKey: true, home: g.home, cache: &g.keyCache,
	}
}

func (g *Google) HasAPIAccounts() bool {
	return len(g.apiKeys().entries()) > 0
}

func (g *Google) ResolveAccountSecret(accountKey string) (contract.AccountSecret, error) {
	return g.apiKeys().resolve(accountKey)
}

func (g *Google) apiQuotaCondition(account contract.LocalAccount) (string, apiv3.QuotaReadCode) {
	return g.apiKeys().quotaCondition(account)
}
