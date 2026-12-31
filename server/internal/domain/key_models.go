package domain

import (
	"slices"
	"strings"

	"odea/shared/modellookup"
)

func WithKeyModels(models []AvailableModel, insts []Installation, accounts []ToolAccount, choices []LevelModelChoice, legacy []UserLevelOverride) []AvailableModel {
	borrowed := keyModels(insts, accounts, choices, legacy)
	seen := make(map[string]bool, len(borrowed))
	for _, model := range borrowed {
		seen[keyModelID(model)] = true
	}
	byID := indexToolAccounts(accounts)
	out := make([]AvailableModel, 0, len(models)+len(borrowed))
	for _, model := range models {
		acc, known := byID[model.ToolAccountID]
		if known && (seen[keyModelID(model)] || toolRefusesKey(model.Tool, insts, acc)) {
			continue
		}
		out = append(out, model)
	}
	return append(out, borrowed...)
}

func keyModelID(model AvailableModel) string {
	return canonicalTool(model.Tool) + "|" + model.DecisionKey() + "|" + BareModelID(model.LevelID())
}

func toolRefusesKey(tool string, insts []Installation, acc ToolAccount) bool {
	acc = WithSubscriptionAccess(acc)
	if acc.AccessMode != AccessModeAPIKey {
		return false
	}
	refused := false
	for _, inst := range insts {
		if canonicalTool(inst.Tool) != canonicalTool(tool) {
			continue
		}
		if toolAcceptsAccount(inst, acc) {
			return false
		}
		refused = true
	}
	return refused
}

func keyModels(insts []Installation, accounts []ToolAccount, choices []LevelModelChoice, legacy []UserLevelOverride) []AvailableModel {
	var out []AvailableModel
	seen := make(map[string]bool)
	for _, acc := range accounts {
		acc = WithSubscriptionAccess(acc)
		if acc.AccessMode != AccessModeAPIKey {
			continue
		}
		for _, inst := range insts {
			for _, model := range keyModelsOn(inst, acc, choices, legacy) {
				if key := keyModelID(model); !seen[key] {
					seen[key] = true
					out = append(out, model)
				}
			}
		}
	}
	for i := range out {
		out[i] = applyChoicesToModel(out, choices, legacy, out[i])
	}
	return out
}

func keyModelsOn(inst Installation, acc ToolAccount, choices []LevelModelChoice, legacy []UserLevelOverride) []AvailableModel {
	tool, provider := canonicalTool(inst.Tool), canonicalProvider(acc.Provider)
	gridTools := gridToolsOf(provider)
	if takes, _ := installationTakesAccount(inst, acc); !takes || slices.Contains(gridTools, tool) {
		return nil
	}
	var declaredIDs []string
	for _, link := range inst.Accounts {
		if link.ToolAccountID == acc.ID {
			declaredIDs = append(declaredIDs, ExtractDeclaredModelIDsFromArray(link.Models)...)
		}
	}
	if len(declaredIDs) == 0 {
		return nil
	}
	var out []AvailableModel
	for _, gridTool := range gridTools {
		own := slices.DeleteFunc(slices.Clone(choices), func(choice LevelModelChoice) bool {
			return canonicalTool(choice.Tool) != gridTool
		})
		for _, line := range ApplyLevelChoices(gridLinesOf(gridTool, provider, declaredIDs), own, legacy) {
			if model, ok := borrowLine(line, tool, acc, declaredIDs); ok {
				out = append(out, model)
			}
		}
	}
	return out
}

func gridToolsOf(provider string) []string {
	var out []string
	for _, line := range modelGrid {
		if canonicalProvider(line.model.Account) == provider && !slices.Contains(out, line.model.Tool) {
			out = append(out, line.model.Tool)
		}
	}
	return out
}

func gridLinesOf(tool, provider string, declaredIDs []string) []AvailableModel {
	declared := make(map[string]string, len(declaredIDs))
	for _, id := range declaredIDs {
		if norm := normalizeModelID(id); declared[norm] == "" {
			declared[norm] = id
		}
	}
	var out []AvailableModel
	for _, line := range modelGrid {
		if line.model.Tool != tool || canonicalProvider(line.model.Account) != provider {
			continue
		}
		if model, ok := line.declaredAs(declared); ok {
			out = append(out, model)
		}
	}
	return out
}

func borrowLine(line AvailableModel, tool string, acc ToolAccount, declaredIDs []string) (AvailableModel, bool) {
	provider := canonicalProvider(acc.Provider)
	if canonicalProvider(line.Account) != provider {
		return AvailableModel{}, false
	}
	allowed := func(id string) bool {
		prefix := modelProviderPrefix(id)
		return (prefix == "" || prefix == provider) && OfferModelAllowed(provider, id, AccountPayer(acc), acc.AccessMode)
	}
	declared := make(DeclaredNames, len(declaredIDs))
	for _, id := range declaredIDs {
		declared.Add(id)
	}
	model := line
	model.GridTool, model.Tool, model.ToolAccountID = line.Tool, tool, acc.ID
	id, ok := declared.Match(line.ID, provider, allowed)
	if !ok {
		base := modellookup.StripEffortSuffix(line.ID)
		at := slices.IndexFunc(declaredIDs, func(candidate string) bool {
			return base != line.ID && strings.EqualFold(BareModelID(candidate), base) && allowed(candidate)
		})
		if at < 0 {
			return AvailableModel{}, false
		}
		id, model.Effort, model.SettingsID = declaredIDs[at], ModelEffortSuffix(line.ID), line.LevelID()
	}
	model.ID = id
	return model, ToolAcceptsReasoning(tool, model.Effort)
}
