package toolaccounts

import (
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

// LevelsPanelModel is a model the owner's machines offer, and the level it serves.
type LevelsPanelModel struct {
	Provider string
	Tool     string
	// Model is the identifier the owner's level settings use.
	Model  string
	Effort string
	// Rank is the level it serves now (the highest one a per-level choice names
	// it for, else its grid level) and DefaultRank the one of the grid; 0: it
	// only runs when named.
	Rank        int
	DefaultRank int
	UpToRank    int
	// ServesRanks are the levels it serves under the owner's choices (#838).
	ServesRanks []int
	// Current: at its level, the one its subscription gives now.
	Current  bool
	QuotaKey string
	// offeredKey identifies the offered model this line lists.
	offeredKey string
}

func panelSameModel(id string) string {
	return strings.ReplaceAll(domain.BareModelID(id), ".", "-")
}

func panelModelKey(tool, provider, id, settingsID string) string {
	return strings.ToLower(domain.NormalizeToolAlias(tool)) + "|" +
		strings.ToLower(strings.TrimSpace(provider)) + "|" +
		panelSameModel(id) + "|" + strings.ToLower(settingsID)
}

func (b *arbitrationBoard) panelCurrentModels(offered []domain.AvailableModel) (map[string]bool, map[string]domain.LevelsServed) {
	bySubscription := make(map[string][]domain.AvailableModel)
	servedByKey := make(map[string]domain.LevelsServed, len(offered))
	for _, m := range offered {
		bySubscription[m.DecisionKey()] = append(bySubscription[m.DecisionKey()], m)
		servedByKey[panelModelKey(m.Tool, m.Account, m.ID, m.SettingsID)] = m.LevelsServed
	}
	arb := b.subscriptionArbiter()
	current := make(map[string]bool)
	for _, models := range bySubscription {
		for _, rank := range domain.AllLevelRanks {
			c := arb.Choose(models, b.accounts, rank, nil)
			if c != nil && c.Model.ServesRank(rank) {
				current[panelModelKey(c.Model.Tool, c.Model.Account, c.Model.ID, c.Model.SettingsID)] = true
			}
		}
	}
	return current, servedByKey
}

func (b *arbitrationBoard) panelModels(installations []domain.Installation) []LevelsPanelModel {
	offered := shared.ResolveDeclaredModelsForAccounts(installations, b.toolAccounts, b.choices, b.overrides)
	current, servedByKey := b.panelCurrentModels(offered)

	var out []LevelsPanelModel
	seen := make(map[string]bool)
	ids := make(map[string]bool)
	add := func(m domain.AvailableModel, resolvedID, levelID string) {
		k := panelModelKey(m.Tool, m.Account, resolvedID, m.SettingsID)
		if seen[k] {
			return
		}
		seen[k] = true
		ids[panelModelKey(m.Tool, m.Account, resolvedID, "")] = true
		entry := b.buildPanelModelEntry(m, levelID, servedByKey, current, k)
		entry.offeredKey = k
		out = append(out, entry)
	}

	resolved := shared.ResolveDeclaredModelsForAccounts(installations, b.toolAccounts, nil, nil)
	for _, m := range domain.ExpandLocalGridModels(domain.ModelsFor(installations), b.toolAccounts) {
		resolved = consumeMatchingGridModels(resolved, m, add)
	}
	addChosen(offered, add)
	b.appendExtraDeclaredModels(installations, ids, add)
	return out
}

func (b *arbitrationBoard) buildPanelModelEntry(
	m domain.AvailableModel,
	levelID string,
	servedByKey map[string]domain.LevelsServed,
	current map[string]bool,
	key string,
) LevelsPanelModel {
	served, ok := servedByKey[key]
	if !ok {
		bare := []domain.AvailableModel{{ID: levelID, Tool: m.Tool, Account: m.Account, SettingsID: m.SettingsID}}
		served = domain.ApplyLevelChoices(bare, b.choices, b.overrides)[0].LevelsServed
	}
	entry := domain.AvailableModel{
		ID: levelID, Tool: m.Tool, Account: m.Account, SettingsID: m.SettingsID,
		Rank: m.Rank, UpToRank: m.UpToRank, LevelsServed: served,
	}
	servesRanks := entry.ServedLevels()
	rank := domain.LevelOfRank(m.Rank)
	if lvl := domain.HighestChosenLevel(b.choices, entry); lvl > 0 {
		rank = lvl
	}
	if len(servesRanks) == 0 {
		rank = 0
	}
	return LevelsPanelModel{
		Provider: m.Account, Tool: m.Tool, Model: levelID, Effort: m.Effort,
		Rank: rank, DefaultRank: domain.LevelOfRank(m.Rank),
		UpToRank: domain.LevelOfRank(m.UpToRank), ServesRanks: servesRanks,
		Current:  len(servesRanks) > 0 && current[key],
		QuotaKey: domain.ResolveModelQuotaPool(m.Account, m.Tool, levelID).QuotaKey,
	}
}

func consumeMatchingGridModels(
	resolved []domain.AvailableModel,
	m domain.AvailableModel,
	add func(m domain.AvailableModel, resolvedID, levelID string),
) []domain.AvailableModel {
	for len(resolved) > 0 {
		r := resolved[0]
		if r.Tool == m.Tool && r.Account == m.Account && r.SettingsID == m.SettingsID && r.Rank == m.Rank && strings.HasPrefix(panelSameModel(r.ID), panelSameModel(m.ID)) {
			add(m, r.ID, m.LevelID())
			resolved = resolved[1:]
			continue
		}
		break
	}
	return resolved
}

func (b *arbitrationBoard) appendExtraDeclaredModels(
	installations []domain.Installation,
	ids map[string]bool,
	add func(m domain.AvailableModel, resolvedID, levelID string),
) {
	accProvByID := make(map[int64]string, len(b.toolAccounts))
	for _, acc := range b.toolAccounts {
		accProvByID[acc.ID] = strings.ToLower(strings.TrimSpace(acc.Provider))
	}
	addDeclared := func(tool, prov string, declared []string) {
		if prov == "" {
			return
		}
		for _, id := range declared {
			if domain.IsToolOwnPick(id) || ids[panelModelKey(tool, prov, id, "")] {
				continue
			}
			add(domain.AvailableModel{Tool: tool, Account: prov}, id, id)
		}
	}
	for _, inst := range installations {
		tool := domain.NormalizeToolAlias(inst.Tool)
		fallbackProv := domain.InstallationProvider(inst, b.toolAccounts)
		if len(inst.Accounts) == 0 {
			addDeclared(tool, fallbackProv, domain.ExtractDeclaredModelIDs(inst.Capabilities))
			continue
		}
		for _, ia := range inst.Accounts {
			prov := accProvByID[ia.ToolAccountID]
			if prov == "" {
				prov = fallbackProv
			}
			addDeclared(tool, prov, domain.ExtractDeclaredModelIDsFromArray(ia.Models))
		}
	}
}

// subscriptionArbiter ranks the models of one subscription, whether or not the
// automatic choice may take it now.
func (b *arbitrationBoard) subscriptionArbiter() domain.Arbiter {
	arb := b.arb.ToolNamed()
	arb.Suspended = nil
	arb.UnusableKey = nil
	return arb
}

// addChosen lists a chosen model the grid holds no line for yet, started like those of
// its {version} line.
func addChosen(offered []domain.AvailableModel, add func(m domain.AvailableModel, resolvedID, levelID string)) {
	for _, m := range offered {
		if m.Effort != "" || m.GridTool != "" {
			add(m, m.ID, m.LevelID())
		}
	}
}
