package domain

import (
	"cmp"
	"strings"
)

type levelSlotKey struct {
	subscription string
	quotaKey     string
}

// LevelWinners keeps at each level one offer per (subscription, quota) (#2740);
// call it after the filters, so that the next tool or grid line can take over.
func (a Arbiter) LevelWinners(models []AvailableModel, accounts map[string]QuotaAccount) []AvailableModel {
	out := append([]AvailableModel(nil), models...)
	for _, level := range AllLevelRanks {
		winners := a.winnersOfLevel(models, level, accounts)
		for idx, model := range models {
			if !servesLevel(model, level) || idx == winners[a.levelSlot(model)] {
				continue
			}
			served := out[idx].LevelsServed
			if !served.Computed() {
				served = LevelsServedOf(model.Rank, model.UpToRank)
				served.MarkComputed()
			}
			served.ClearLevel(level)
			out[idx].LevelsServed = served
		}
	}
	return out
}

func (a Arbiter) winnersOfLevel(models []AvailableModel, level int, accounts map[string]QuotaAccount) map[levelSlotKey]int {
	winners := make(map[levelSlotKey]int)
	for idx, model := range models {
		if !servesLevel(model, level) {
			continue
		}
		slot := a.levelSlot(model)
		if winner, taken := winners[slot]; !taken || a.compareSlotCandidates(model, models[winner], level, accounts) < 0 {
			winners[slot] = idx
		}
	}
	return winners
}

func (a Arbiter) compareSlotCandidates(left, right AvailableModel, level int, accounts map[string]QuotaAccount) int {
	if diff := cmp.Compare(boolToInt(a.isSaturatedModel(left, accounts)), boolToInt(a.isSaturatedModel(right, accounts))); diff != 0 {
		return diff
	}
	if diff := cmp.Compare(boolToInt(!left.ChosenLevels.Has(level)), boolToInt(!right.ChosenLevels.Has(level))); diff != 0 {
		return diff
	}
	if diff := cmp.Compare(a.toolPlace(left), a.toolPlace(right)); diff != 0 {
		return diff
	}
	if diff := cmp.Compare(canonicalTool(left.Tool), canonicalTool(right.Tool)); diff != 0 {
		return diff
	}
	if diff := cmp.Compare(boolToInt(isNotchOf(left, level)), boolToInt(isNotchOf(right, level))); diff != 0 {
		return diff
	}
	if diff := cmp.Compare(gridOrder(left), gridOrder(right)); diff != 0 {
		return diff
	}
	return cmp.Or(
		cmp.Compare(left.LevelID(), right.LevelID()),
		cmp.Compare(left.ID, right.ID),
		cmp.Compare(left.Effort, right.Effort),
	)
}

func (a Arbiter) quotaKeyOf(model AvailableModel) string {
	if len(model.Scopes) > 0 {
		scope := ""
		for _, item := range model.Scopes {
			if item != "" {
				scope = strings.ToLower(strings.TrimSpace(item))
			}
		}
		prov := canonicalProvider(model.Account)
		if prov == "" {
			prov = ProviderOfTool(model.Tool)
		}
		return QuotaPoolOfScope(prov, scope).QuotaKey
	}
	return ResolveModelQuotaPool(model.Account, model.Tool, model.ID).QuotaKey
}

func (a Arbiter) levelSlot(model AvailableModel) levelSlotKey {
	return levelSlotKey{
		subscription: model.DecisionKey(),
		quotaKey:     a.quotaKeyOf(model),
	}
}

func compareQuotaKeys(provider, left, right string) int {
	if left == right {
		return 0
	}
	keys := AccountQuotaKeys("", provider)
	if diff := cmp.Compare(QuotaKeyPosition(keys, left), QuotaKeyPosition(keys, right)); diff != 0 {
		return diff
	}
	return cmp.Compare(left, right)
}

func servesLevel(model AvailableModel, level int) bool {
	if model.LevelsServed.Computed() {
		return model.LevelsServed.Has(level)
	}
	return LevelsServedOf(model.Rank, model.UpToRank).Has(level)
}
