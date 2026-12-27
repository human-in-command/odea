package domain

import "strings"

// SessionSubscriptionKey resolves the subscription key an open session counts
// against: its explicit tool_account_id first, then an unambiguous installation
// binding on its machine, then a single matching account for its provider.
// Ambiguous legacy sessions with multiple sibling accounts return "".
func SessionSubscriptionKey(sess ArbitrationSession, installations []Installation, accounts []ToolAccount) string {
	if sess.ToolAccountID != nil && *sess.ToolAccountID > 0 {
		return SubscriptionKey(*sess.ToolAccountID, "")
	}
	tool := InferSessionTool(sess.Adapter, sess.AgentType)
	if tool == "" {
		return ""
	}
	if accID := toolInstallationsAccountIDOnMachine(tool, sess.MachineID, installations); accID > 0 {
		return SubscriptionKey(accID, "")
	}
	prov := ToolInstallationsProviderOnMachine(tool, sess.MachineID, installations, accounts)
	if prov == "" {
		prov = ToolProvider(tool)
	}
	prov = canonicalProvider(prov)
	if prov == "" {
		return ""
	}
	return uniqueProviderAccountKey(prov, accounts)
}

func toolInstallationsAccountIDOnMachine(tool string, machineID int64, installations []Installation) int64 {
	norm := NormalizeToolAlias(strings.TrimSpace(tool))
	if norm == "" {
		return 0
	}
	var found int64
	for _, inst := range installations {
		if machineID > 0 && inst.MachineID != machineID {
			continue
		}
		if !strings.EqualFold(NormalizeToolAlias(inst.Tool), norm) {
			continue
		}
		accID, ambiguous := installationUniqueAccountID(inst)
		if ambiguous {
			return 0
		}
		if accID <= 0 {
			continue
		}
		if found == 0 {
			found = accID
		} else if found != accID {
			return 0
		}
	}
	return found
}

func installationUniqueAccountID(inst Installation) (int64, bool) {
	if len(inst.Accounts) > 0 {
		var found int64
		for _, ia := range inst.Accounts {
			if ia.ToolAccountID <= 0 {
				continue
			}
			if found == 0 {
				found = ia.ToolAccountID
			} else if found != ia.ToolAccountID {
				return 0, true
			}
		}
		return found, false
	}
	if inst.ToolAccountID != nil && *inst.ToolAccountID > 0 {
		return *inst.ToolAccountID, false
	}
	return 0, false
}

func uniqueProviderAccountKey(prov string, accounts []ToolAccount) string {
	var matched *ToolAccount
	for i := range accounts {
		if canonicalProvider(accounts[i].Provider) != prov {
			continue
		}
		if matched != nil {
			return ""
		}
		matched = &accounts[i]
	}
	if matched == nil {
		return prov
	}
	return SubscriptionKey(matched.ID, matched.Provider)
}

// ExpandCatalogForAccounts duplicates provider-only catalog entries onto each
// matching subscription in accounts so level candidate evaluation reasons per
// subscription rather than per provider.
func ExpandCatalogForAccounts(catalog []AvailableModel, accounts []ToolAccount) []AvailableModel {
	return ExpandCatalogForInstallations(catalog, nil, accounts)
}

// ExpandCatalogForInstallations expands provider-only catalog entries onto the
// subscriptions bound to each (tool, provider) pair on installations, or all
// matching owner subscriptions when no explicit binding exists for that pair.
func ExpandCatalogForInstallations(catalog []AvailableModel, installations []Installation, accounts []ToolAccount) []AvailableModel {
	if len(accounts) == 0 {
		return catalog
	}
	accProvByID := make(map[int64]string, len(accounts))
	accsByProv := make(map[string][]int64)
	for _, acc := range accounts {
		if acc.ID <= 0 {
			continue
		}
		prov := canonicalProvider(acc.Provider)
		if prov == "" {
			continue
		}
		accProvByID[acc.ID] = prov
		accsByProv[prov] = append(accsByProv[prov], acc.ID)
	}
	boundByToolProv := collectBoundAccountIDs(installations, accProvByID)
	out := make([]AvailableModel, 0, len(catalog))
	for _, m := range catalog {
		if m.ToolAccountID > 0 {
			out = append(out, m)
			continue
		}
		prov := canonicalProvider(m.Account)
		toolKey := strings.ToLower(NormalizeToolAlias(strings.TrimSpace(m.Tool)))
		ids := boundByToolProv[toolKey+"|"+prov]
		if len(ids) == 0 {
			ids = accsByProv[prov]
		}
		if len(ids) == 0 {
			out = append(out, m)
			continue
		}
		for _, id := range ids {
			dup := m
			dup.ToolAccountID = id
			out = append(out, dup)
		}
	}
	return out
}

func collectBoundAccountIDs(installations []Installation, accProvByID map[int64]string) map[string][]int64 {
	bound := make(map[string][]int64)
	seen := make(map[string]map[int64]bool)
	record := func(toolKey string, accID int64) {
		prov := accProvByID[accID]
		if toolKey == "" || prov == "" {
			return
		}
		k := toolKey + "|" + prov
		if seen[k] == nil {
			seen[k] = make(map[int64]bool)
		}
		if seen[k][accID] {
			return
		}
		seen[k][accID] = true
		bound[k] = append(bound[k], accID)
	}
	for _, inst := range installations {
		toolKey := strings.ToLower(NormalizeToolAlias(strings.TrimSpace(inst.Tool)))
		if len(inst.Accounts) > 0 {
			for _, ia := range inst.Accounts {
				record(toolKey, ia.ToolAccountID)
			}
			continue
		}
		if inst.ToolAccountID != nil && *inst.ToolAccountID > 0 {
			record(toolKey, *inst.ToolAccountID)
		}
	}
	return bound
}
