package domain

import (
	"slices"

	"odea/shared/apiv3"
)

type CacheLifetimeInput struct {
	Tool        string
	Provider    string
	Access      ToolAccountType
	Requested   CacheWriteTTL
	LastWrite5m int64
	LastWrite1h int64
}

func (c *ModelCatalog) SessionCacheLifetime(in CacheLifetimeInput) apiv3.SessionCacheLifetime {
	switch {
	case in.LastWrite1h > 0:
		return sessionCacheChoice(apiv3.CacheLifetimeMeasured, CacheWriteTTL1h)
	case in.LastWrite5m > 0:
		return sessionCacheChoice(apiv3.CacheLifetimeMeasured, CacheWriteTTL5m)
	}
	provider, _ := c.Provider(in.Provider)
	spec := provider.PromptCache[in.Access]
	if c.cacheChoiceOffered(in.Tool, spec, in.Requested) {
		return sessionCacheChoice(apiv3.CacheLifetimeRequested, in.Requested)
	}
	if spec.Usual != nil {
		return apiv3.SessionCacheLifetime{Origin: apiv3.CacheLifetimeUsual, Lifetime: cloneCacheLifetime(spec.Usual)}
	}
	return apiv3.SessionCacheLifetime{Origin: apiv3.CacheLifetimeUnknown}
}

func (c *ModelCatalog) cacheChoiceOffered(toolName string, spec ProviderCacheSpec, choice CacheWriteTTL) bool {
	tool, _ := c.Tool(toolName)
	return tool.PromptCache != nil && slices.Contains(tool.PromptCache.Choices, choice) && slices.Contains(spec.Choices, choice)
}

func sessionCacheChoice(origin apiv3.CacheLifetimeOrigin, choice CacheWriteTTL) apiv3.SessionCacheLifetime {
	minutes := 5
	if choice == CacheWriteTTL1h {
		minutes = 60
	}
	return apiv3.SessionCacheLifetime{
		Origin:   origin,
		Lifetime: &apiv3.CacheLifetime{Precision: apiv3.CachePrecisionFixed, Minutes: minutes},
	}
}

func cloneCacheLifetime(lifetime *apiv3.CacheLifetime) *apiv3.CacheLifetime {
	if lifetime == nil {
		return nil
	}
	clone := *lifetime
	return &clone
}
