package domain

import "strings"

// PreferredToolsOf is the tool the owner set on each subscription.
func PreferredToolsOf(accounts []ToolAccount) map[string]string {
	out := make(map[string]string)
	countByProv := make(map[string]int, len(accounts))
	for _, acc := range accounts {
		if prov := canonicalProvider(acc.Provider); prov != "" {
			countByProv[prov]++
		}
	}
	for _, acc := range accounts {
		tool := canonicalTool(acc.PreferredTool)
		if tool == "" {
			continue
		}
		out[SubscriptionKey(acc.ID, acc.Provider)] = tool
		if prov := canonicalProvider(acc.Provider); prov != "" && countByProv[prov] == 1 {
			out[prov] = tool
		}
	}
	return out
}

func canonicalTool(tool string) string { return strings.ToLower(NormalizeToolAlias(tool)) }

func canonicalProvider(provider string) string { return strings.ToLower(strings.TrimSpace(provider)) }

// toolPlace orders the tools of one subscription: its preferred tool, its native tool,
// the default order, then any other tool.
func (a Arbiter) toolPlace(m AvailableModel) int {
	tool := canonicalTool(m.Tool)
	pref := a.PreferredTools[m.DecisionKey()]
	if pref == "" && m.ToolAccountID > 0 {
		pref = a.PreferredTools[canonicalProvider(m.Account)]
	}
	if pref != "" && tool == pref {
		return 0
	}
	if IsNativeProvider(m.Tool, m.Account) {
		return 1
	}
	order := ActiveModelCatalog().DefaultToolOrder()
	for i, name := range order {
		if tool == name {
			return 2 + i
		}
	}
	return 2 + len(order)
}
