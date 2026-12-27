package orchestration

import (
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

// LevelsPanelSlot is what one quota of a subscription gives at one level; Tool, Model
// and Effort are empty when it gives nothing.
type LevelsPanelSlot struct {
	AccountID int64
	QuotaKey  string
	Rank      int
	Tool      string
	Model     string
	Effort    string
	Source    domain.LevelSlotSource
}

func (b *arbitrationBoard) accountType(accountID int64) string {
	for _, acc := range b.toolAccounts {
		if acc.ID == accountID {
			return acc.Type
		}
	}
	return ""
}

func (b *arbitrationBoard) quotaPoolOf(accountID int64, provider, tool, modelID string) domain.ModelQuotaPool {
	return domain.AccountModelQuotaPool(b.accountType(accountID), provider, tool, modelID)
}

// panelSlots lists, in the order of the subscriptions, their declared quotas and the
// levels, the model each would give with the rule that arbitrates a launch.
func (b *arbitrationBoard) panelSlots(installations []domain.Installation, accounts []LevelsPanelAccount, listed []LevelsPanelModel) []LevelsPanelSlot {
	settingsIDs := make(map[string]string, len(listed))
	for _, line := range listed {
		settingsIDs[line.offeredKey] = line.Model
	}
	offered := shared.ResolveDeclaredModelsForAccounts(installations, b.toolAccounts, b.choices, b.overrides)
	arb := b.subscriptionArbiter()
	var out []LevelsPanelSlot
	for _, acc := range accounts {
		byQuota := make(map[string][]domain.AvailableModel)
		for _, m := range offered {
			sameProvider := m.ToolAccountID == 0 && strings.EqualFold(m.Account, acc.Provider)
			if m.DecisionKey() != domain.SubscriptionKey(acc.ID, acc.Provider) && !sameProvider {
				continue
			}
			key := b.quotaPoolOf(acc.ID, acc.Provider, m.Tool, m.ID).QuotaKey
			byQuota[key] = append(byQuota[key], m)
		}
		for _, key := range domain.AccountQuotaKeys(b.accountType(acc.ID), acc.Provider) {
			for _, rank := range domain.AllLevelRanks {
				slot := LevelsPanelSlot{AccountID: acc.ID, QuotaKey: key, Rank: rank, Source: domain.LevelSlotNone}
				out = append(out, b.panelSlot(arb, byQuota[key], slot, settingsIDs))
			}
		}
	}
	return out
}

// panelSlot fills a slot with the identifier the level settings know the model by.
func (b *arbitrationBoard) panelSlot(arb domain.Arbiter, models []domain.AvailableModel, slot LevelsPanelSlot, settingsIDs map[string]string) LevelsPanelSlot {
	best := arb.Choose(models, b.accounts, slot.Rank, nil)
	if best == nil || !best.Model.ServesRank(slot.Rank) {
		for _, m := range models {
			if domain.LevelEmptiedByChoice(b.choices, m, slot.Rank) {
				slot.Source = domain.LevelSlotChoice
			}
		}
		return slot
	}
	model := best.Model
	if id, ok := settingsIDs[panelModelKey(model.Tool, model.Account, model.ID, model.SettingsID)]; ok {
		model.SettingsID = id
	}
	slot.Tool, slot.Model, slot.Effort = model.Tool, model.LevelID(), model.Effort
	slot.Source = domain.LevelSlotSourceOf(b.choices, model, slot.Rank)
	return slot
}
