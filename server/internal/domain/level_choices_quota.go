package domain

import (
	"slices"
	"strings"
)

func (c *LevelModelChoice) SetStoredModel(modelID *string) {
	c.Default = modelID == nil
	if modelID != nil {
		c.ModelID = *modelID
	}
}

// Per level: quota, then exact provider, then "" (#2740); the replaced choices are dropped.
func choicesForModel(choices []LevelModelChoice, model AvailableModel) []LevelModelChoice {
	if !slices.ContainsFunc(choices, func(c LevelModelChoice) bool { return c.QuotaKey != "" || c.Provider == "" }) {
		return choices
	}
	tool := strings.ToLower(NormalizeToolAlias(model.Tool))
	provider := strings.ToLower(strings.TrimSpace(model.Account))
	if provider == "" {
		provider = ProviderOfTool(tool)
	}
	quota := ResolveModelQuotaPool(provider, tool, model.LevelID()).QuotaKey
	sameTool := func(c LevelModelChoice) bool { return strings.ToLower(NormalizeToolAlias(c.Tool)) == tool }
	sameProvider := func(c LevelModelChoice) bool { return strings.ToLower(strings.TrimSpace(c.Provider)) == provider }
	quotaLevels, providerLevels := map[int]bool{}, map[int]bool{}
	for _, c := range choices {
		if !sameTool(c) || !sameProvider(c) {
			continue
		}
		if c.QuotaKey == "" {
			providerLevels[c.LevelRank] = true
		} else if c.QuotaKey == quota {
			quotaLevels[c.LevelRank] = true
		}
	}
	out := make([]LevelModelChoice, 0, len(choices))
	for _, c := range choices {
		switch {
		case c.QuotaKey != "":
			if c.QuotaKey != quota || c.Default || !sameTool(c) || !sameProvider(c) {
				continue
			}
		case sameTool(c) && quotaLevels[c.LevelRank]:
			continue
		case sameTool(c) && strings.TrimSpace(c.Provider) == "" && providerLevels[c.LevelRank]:
			continue
		}
		out = append(out, c)
	}
	return out
}

func effectiveChoice(choices []LevelModelChoice, choice LevelModelChoice) ([]LevelModelChoice, bool) {
	provider := strings.ToLower(strings.TrimSpace(choice.Provider))
	if provider == "" {
		provider = ProviderOfTool(NormalizeToolAlias(choice.Tool))
	}
	effective := choicesForModel(choices, AvailableModel{ID: strings.TrimSpace(choice.ModelID), Account: provider, Tool: choice.Tool})
	return effective, slices.Contains(effective, choice)
}

func LevelChoiceFitsQuota(provider, tool, quotaKey, modelID string) bool {
	entry, ok := ActiveModelCatalog().Provider(provider)
	if !ok || !slices.Contains(entry.IndependentQuotaPools, quotaKey) {
		return false
	}
	return modelID == "" || ResolveModelQuotaPool(provider, tool, modelID).QuotaKey == quotaKey
}
