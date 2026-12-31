package domain

import (
	"maps"
	"slices"

	"odea/shared/apiv3"
	"odea/shared/modellookup"
)

func (c *ModelCatalog) index() *modellookup.Index {
	if c == nil {
		return nil
	}
	if c.lookup != nil {
		return c.lookup
	}
	return modellookup.NewIndex(c.ToAPIV3())
}

func (c *ModelCatalog) ToAPIV3() apiv3.ModelCatalogResponse {
	if c == nil {
		return apiv3.ModelCatalogResponse{
			WindowSuffixes: map[string]apiv3.CatalogContextWindow{},
			Providers:      map[string]apiv3.CatalogProvider{},
			Tools:          map[string]apiv3.CatalogTool{},
			Families:       []apiv3.CatalogModelFamily{},
			Models:         map[string]apiv3.CatalogModel{},
		}
	}

	windowSuffixes := make(map[string]apiv3.CatalogContextWindow, len(c.WindowSuffixes))
	for key, win := range c.WindowSuffixes {
		windowSuffixes[key] = projectContextWindow(win)
	}

	providers := make(map[string]apiv3.CatalogProvider, len(c.Providers))
	for key, prov := range c.Providers {
		out := projectProvider(prov)
		out.CacheRatios = c.providerCacheRatios(key)
		providers[key] = out
	}

	tools := make(map[string]apiv3.CatalogTool, len(c.Tools))
	for key, tool := range c.Tools {
		tools[key] = projectTool(tool)
	}

	families := make([]apiv3.CatalogModelFamily, 0, len(c.Families))
	for _, fam := range c.Families {
		families = append(families, projectFamily(fam))
	}

	models := make(map[string]apiv3.CatalogModel, len(c.Models))
	for key, model := range c.Models {
		models[key] = projectModel(model)
	}

	return apiv3.ModelCatalogResponse{
		Version:           c.Version,
		CanonicalPrefixes: slices.Clone(c.CanonicalPrefixes),
		WindowSuffixes:    windowSuffixes,
		Providers:         providers,
		Tools:             tools,
		Families:          families,
		Models:            models,
	}
}

func projectContextWindow(win ContextWindowSpec) apiv3.CatalogContextWindow {
	return apiv3.CatalogContextWindow{
		Tokens:      win.Tokens,
		Reliability: apiv3.CatalogReliability(win.Reliability),
		Source:      win.Source,
	}
}

func projectContextWindowPtr(win *ContextWindowSpec) *apiv3.CatalogContextWindow {
	if win == nil {
		return nil
	}
	out := projectContextWindow(*win)
	return &out
}

func projectProvider(prov ProviderSpec) apiv3.CatalogProvider {
	out := apiv3.CatalogProvider{
		DisplayName:  prov.DisplayName,
		ScopeOrder:   slices.Clone(prov.ScopeOrder),
		DefaultScope: prov.DefaultScope,
		PromptCache:  projectProviderCache(prov.PromptCache),
		AccessModes:  slices.Clone(prov.AccessModes),
	}
	if prov.OfferPolicy != nil {
		out.OfferPolicy = &apiv3.CatalogOfferPolicy{
			Mode:           apiv3.OfferPolicyMode(prov.OfferPolicy.Mode),
			RequiredPrefix: prov.OfferPolicy.RequiredPrefix,
			FreeSuffix:     prov.OfferPolicy.FreeSuffix,
			FreeRouter:     prov.OfferPolicy.FreeRouter,
			Whitelist:      slices.Clone(prov.OfferPolicy.Whitelist),
		}
	}
	return out
}

func projectTool(tool ToolSpec) apiv3.CatalogTool {
	var efforts []apiv3.EffortLevel
	if len(tool.AcceptedEfforts) > 0 {
		efforts = make([]apiv3.EffortLevel, len(tool.AcceptedEfforts))
		for i, eff := range tool.AcceptedEfforts {
			efforts[i] = apiv3.EffortLevel(eff)
		}
	}
	return apiv3.CatalogTool{
		DisplayName:               tool.DisplayName,
		Family:                    tool.Family,
		Icon:                      tool.Icon,
		Engine:                    tool.Engine,
		NativeProvider:            tool.NativeProvider,
		Account:                   tool.Account,
		Aliases:                   slices.Clone(tool.Aliases),
		MultiProvider:             tool.MultiProvider,
		AutoOrder:                 tool.AutoOrder,
		Connectable:               tool.Connectable,
		AutoRead:                  tool.AutoRead,
		DefaultMetricNature:       apiv3.MetricNature(tool.DefaultMetricNature),
		SupportsWorktreeIsolation: tool.SupportsWorktreeIsolation,
		AcceptedEfforts:           efforts,
		AcceptsAnyEffort:          tool.AcceptsAnyEffort,
		FallbackModels:            slices.Clone(tool.FallbackModels),
		DefaultModel:              tool.DefaultModel,
		PromptCache:               projectPromptCache(tool.PromptCache),
	}
}

func projectPromptCache(cache *PromptCacheSpec) *apiv3.CatalogPromptCache {
	if cache == nil {
		return nil
	}
	return &apiv3.CatalogPromptCache{Choices: projectCacheChoices(cache.Choices), Source: cache.Source}
}

func projectProviderCache(byAccess map[ToolAccountType]ProviderCacheSpec) map[ToolAccountType]apiv3.CatalogProviderCache {
	if len(byAccess) == 0 {
		return nil
	}
	out := make(map[ToolAccountType]apiv3.CatalogProviderCache, len(byAccess))
	for access, spec := range byAccess {
		out[access] = apiv3.CatalogProviderCache{
			SetBy:     apiv3.PromptCacheSetter(spec.SetBy),
			Usual:     cloneCacheLifetime(spec.Usual),
			Choices:   projectCacheChoices(spec.Choices),
			PastLimit: cloneCacheLifetime(spec.PastLimit),
			Source:    spec.Source,
		}
	}
	return out
}

func projectCacheChoices(choices []CacheWriteTTL) []apiv3.PromptCacheChoice {
	var out []apiv3.PromptCacheChoice
	for _, choice := range choices {
		out = append(out, apiv3.PromptCacheChoice(choice))
	}
	return out
}

func projectFamily(fam ModelFamilySpec) apiv3.CatalogModelFamily {
	return apiv3.CatalogModelFamily{
		ID:                fam.ID,
		Prefix:            fam.Prefix,
		ExcludeSubstrings: slices.Clone(fam.ExcludeSubstrings),
		Provider:          fam.Provider,
		QuotaScopes:       maps.Clone(fam.QuotaScopes),
		ContextWindow:     projectContextWindowPtr(fam.ContextWindow),
	}
}

func projectModel(model ModelSpec) apiv3.CatalogModel {
	return apiv3.CatalogModel{
		Provider:       model.Provider,
		Family:         model.Family,
		DisplayName:    model.DisplayName,
		Aliases:        slices.Clone(model.Aliases),
		QuotaScopes:    maps.Clone(model.QuotaScopes),
		RetiredInTools: slices.Clone(model.RetiredInTools),
		ContextWindow:  projectContextWindowPtr(model.ContextWindow),
	}
}
