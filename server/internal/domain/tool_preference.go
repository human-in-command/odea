package domain

import "strings"

// Which tool carries a launch, once the subscription and the model are chosen: several
// tools can use the same subscription with the same model.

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

// withBestTool returns the chosen model under the tool that should carry it, among the
// candidates of the same subscription and model. The order of the candidates settles a tie.
func (a Arbiter) withBestTool(chosen AvailableModel, candidates []AvailableModel, accounts map[string]QuotaAccount) AvailableModel {
	best, place := chosen, a.toolPlace(chosen)
	for _, m := range candidates {
		if !sameOffer(m, chosen) || a.isSaturatedModel(m, accounts) != a.isSaturatedModel(chosen, accounts) {
			continue
		}
		if p := a.toolPlace(m); p < place {
			best, place = m, p
		}
	}
	return best
}

// sameOffer reports whether two entries are the same model of the same subscription, with
// the same effort and level, whatever the tool.
func sameOffer(x, y AvailableModel) bool {
	return x.DecisionKey() == y.DecisionKey() && x.Rank == y.Rank && x.Effort == y.Effort &&
		strings.EqualFold(BareModelID(x.ID), BareModelID(y.ID))
}
