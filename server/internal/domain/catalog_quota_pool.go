package domain

import (
	"slices"
	"strings"
)

const MaxIndependentQuotaPoolKeyLen = 40

type ModelQuotaPool struct {
	QuotaKey string
	Sublimit string
}

func (c *ModelCatalog) ResolveModelQuotaPool(provider, tool, modelID string) ModelQuotaPool {
	prov := strings.ToLower(strings.TrimSpace(provider))
	if prov == "" {
		prov = c.ProviderOfTool(tool)
	}
	scope := ""
	for _, sc := range c.ScopesForModel(tool, modelID, prov) {
		if sc != "" {
			scope = strings.ToLower(strings.TrimSpace(sc))
		}
	}
	return c.QuotaPoolOfScope(prov, scope)
}

func (c *ModelCatalog) QuotaPoolOfScope(provider, scope string) ModelQuotaPool {
	if p, ok := c.Provider(provider); ok && scope != "" && slices.Contains(p.IndependentQuotaPools, scope) {
		return ModelQuotaPool{QuotaKey: scope}
	}
	return ModelQuotaPool{Sublimit: scope}
}

func QuotaPoolOfScope(provider, scope string) ModelQuotaPool {
	return ActiveModelCatalog().QuotaPoolOfScope(provider, scope)
}

func ResolveModelQuotaPool(provider, tool, modelID string) ModelQuotaPool {
	return ActiveModelCatalog().ResolveModelQuotaPool(provider, tool, modelID)
}
