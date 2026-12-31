package shared

import (
	"strconv"
	"strings"

	"odea/server/internal/domain"
)

type declaredModelIndex struct {
	installedTools    map[string]bool
	byTool            map[string]domain.DeclaredNames
	capByTool         map[string]domain.DeclaredNames
	byToolProv        map[string]domain.DeclaredNames
	byToolAcc         map[string]domain.DeclaredNames
	boundByToolProv   map[string][]int64
	boundSeen         map[string]bool
	hasExplicitLinks  map[string]bool
	hasUnbound        map[string]bool
	hasParallelLegacy map[string]bool
}

func toolAccKey(tool string, accountID int64) string {
	return tool + "|" + strconv.FormatInt(accountID, 10)
}

func indexDeclaredModels(installations []domain.Installation, accounts []domain.ToolAccount) declaredModelIndex {
	accProvByID := make(map[int64]string, len(accounts))
	for _, a := range accounts {
		accProvByID[a.ID] = strings.ToLower(strings.TrimSpace(a.Provider))
	}
	idx := declaredModelIndex{
		installedTools:    make(map[string]bool, len(installations)),
		byTool:            make(map[string]domain.DeclaredNames, len(installations)),
		capByTool:         make(map[string]domain.DeclaredNames, len(installations)),
		byToolProv:        make(map[string]domain.DeclaredNames),
		byToolAcc:         make(map[string]domain.DeclaredNames),
		boundByToolProv:   make(map[string][]int64),
		boundSeen:         make(map[string]bool),
		hasExplicitLinks:  make(map[string]bool),
		hasUnbound:        make(map[string]bool),
		hasParallelLegacy: make(map[string]bool),
	}
	for _, inst := range installations {
		idx.addInstallation(inst, accProvByID)
	}
	return idx
}

func (idx *declaredModelIndex) recordBound(tl, norm, prov string, accountID int64) {
	if prov == "" || accountID <= 0 {
		return
	}
	add := func(t string) {
		if t == "" {
			return
		}
		k := t + "|" + prov
		seenKey := k + "|" + strconv.FormatInt(accountID, 10)
		if idx.boundSeen[seenKey] {
			return
		}
		idx.boundSeen[seenKey] = true
		idx.boundByToolProv[k] = append(idx.boundByToolProv[k], accountID)
	}
	add(tl)
	if norm != "" && norm != tl {
		add(norm)
	}
}

func (idx *declaredModelIndex) markToolFlag(dst map[string]bool, tl, norm string) {
	dst[tl] = true
	if norm != "" && norm != tl {
		dst[norm] = true
	}
}

func (idx *declaredModelIndex) addInstallation(inst domain.Installation, accProvByID map[int64]string) {
	tl := strings.ToLower(strings.TrimSpace(inst.Tool))
	if tl == "" {
		return
	}
	norm := strings.ToLower(domain.NormalizeToolAlias(inst.Tool))
	idx.markToolFlag(idx.installedTools, tl, norm)
	capIDs := domain.ExtractDeclaredModelIDs(inst.Capabilities)
	if len(capIDs) > 0 {
		addDeclaredIDsForTool(idx.byTool, tl, norm, capIDs)
		addDeclaredIDsForTool(idx.capByTool, tl, norm, capIDs)
	}
	if len(inst.Accounts) > 0 {
		idx.markToolFlag(idx.hasExplicitLinks, tl, norm)
		for _, ia := range inst.Accounts {
			iaIDs := domain.ExtractDeclaredModelIDsFromArray(ia.Models)
			if len(iaIDs) > 0 {
				addDeclaredIDsForTool(idx.byTool, tl, norm, iaIDs)
			}
			prov := accProvByID[ia.ToolAccountID]
			if prov == "" {
				continue
			}
			idx.recordBound(tl, norm, prov, ia.ToolAccountID)
			if len(iaIDs) > 0 {
				addDeclaredIDsForToolProv(idx.byToolProv, tl, norm, prov, iaIDs)
				addDeclaredIDsForToolAcc(idx.byToolAcc, tl, norm, ia.ToolAccountID, iaIDs)
			}
		}
		return
	}
	if inst.ToolAccountID != nil && *inst.ToolAccountID > 0 {
		idx.markToolFlag(idx.hasExplicitLinks, tl, norm)
		if prov := accProvByID[*inst.ToolAccountID]; prov != "" {
			idx.recordBound(tl, norm, prov, *inst.ToolAccountID)
			if len(capIDs) > 0 {
				addDeclaredIDsForToolAcc(idx.byToolAcc, tl, norm, *inst.ToolAccountID, capIDs)
			}
		}
		if domain.ParallelAccountsOfInstallation(inst) != domain.ParallelAccountsNo && len(capIDs) > 0 {
			idx.markToolFlag(idx.hasParallelLegacy, tl, norm)
		}
		return
	}
	idx.markToolFlag(idx.hasUnbound, tl, norm)
}

func addDeclaredIDsForToolAcc(dst map[string]domain.DeclaredNames, tl, norm string, accountID int64, ids []string) {
	addDeclaredIDs(dst, toolAccKey(tl, accountID), ids)
	if norm != "" && norm != tl {
		addDeclaredIDs(dst, toolAccKey(norm, accountID), ids)
	}
}

func addDeclaredIDsForTool(dst map[string]domain.DeclaredNames, tl, norm string, ids []string) {
	addDeclaredIDs(dst, tl, ids)
	if norm != "" && norm != tl {
		addDeclaredIDs(dst, norm, ids)
	}
}

func addDeclaredIDsForToolProv(dst map[string]domain.DeclaredNames, tl, norm, prov string, ids []string) {
	addDeclaredIDs(dst, tl+"|"+prov, ids)
	if norm != "" && norm != tl {
		addDeclaredIDs(dst, norm+"|"+prov, ids)
	}
}

func addDeclaredIDs(dst map[string]domain.DeclaredNames, key string, ids []string) {
	if len(ids) == 0 {
		return
	}
	if dst[key] == nil {
		dst[key] = make(domain.DeclaredNames, len(ids))
	}
	for _, id := range ids {
		dst[key].Add(id)
	}
}

// offeredLine is a grid model looked up among the declared ones: a declaration
// the provider refuses does not stop the search.
type offeredLine struct {
	modelID, provider string
	allowed           func(string) bool
}

func (l offeredLine) matchIn(declared domain.DeclaredNames) (string, bool) {
	return declared.Match(l.modelID, l.provider, l.allowed)
}

// resolveLocalAccount: resolution for one LOCAL subscription — only the models
// that specific account declares on the installation (byToolAcc), never another
// local or remote account's declarations.
func (idx declaredModelIndex) resolveLocalAccount(toolLower string, accountID int64, line offeredLine) (string, bool) {
	return line.matchIn(idx.byToolAcc[toolAccKey(toolLower, accountID)])
}

func (idx declaredModelIndex) resolveAccount(toolLower string, accountID int64, line offeredLine) (string, bool) {
	if declared := idx.byToolAcc[toolAccKey(toolLower, accountID)]; len(declared) > 0 {
		return line.matchIn(declared)
	}
	if declared := idx.capByTool[toolLower]; len(declared) > 0 {
		return line.matchIn(declared)
	}
	declared := idx.byTool[toolLower]
	if len(declared) == 0 {
		if len(idx.byTool) > 0 {
			return "", false
		}
		return line.modelID, true
	}
	return line.matchIn(declared)
}

func (idx declaredModelIndex) resolve(toolLower string, line offeredLine) (string, bool) {
	if line.provider != "" {
		if declared := idx.byToolProv[toolLower+"|"+line.provider]; len(declared) > 0 {
			return line.matchIn(declared)
		}
	}
	declared := idx.byTool[toolLower]
	if len(declared) == 0 {
		// Once at least one installation on the machine declares a model catalog,
		// installations without a declared catalog must not be eligible for
		// speculative IDs of the grid that the host connector will reject.
		if len(idx.byTool) > 0 {
			return "", false
		}
		return line.modelID, true
	}
	return line.matchIn(declared)
}

func accountsForOffers(accounts []domain.ToolAccount) (map[string]bool, map[int64]boundAccount) {
	localProvs := map[string]bool{"local": true}
	knownAccs := make(map[int64]boundAccount, len(accounts))
	for _, acc := range accounts {
		local := domain.EffectiveAccountBillingTier(acc) == domain.BillingTierLocal
		knownAccs[acc.ID] = boundAccount{
			local: local,
			payer: domain.AccountPayer(acc),
			mode:  domain.WithSubscriptionAccess(acc).AccessMode,
		}
		if !local {
			continue
		}
		if prov := strings.ToLower(strings.TrimSpace(acc.Provider)); prov != "" {
			localProvs[prov] = true
		}
	}
	return localProvs, knownAccs
}

func nonLocalAccountsByProvider(accounts []domain.ToolAccount) map[string][]int64 {
	out := make(map[string][]int64)
	for _, acc := range accounts {
		if acc.ID <= 0 || domain.EffectiveAccountBillingTier(acc) == domain.BillingTierLocal {
			continue
		}
		if prov := strings.ToLower(strings.TrimSpace(acc.Provider)); prov != "" {
			out[prov] = append(out[prov], acc.ID)
		}
	}
	return out
}

// boundAccount is the account a candidate is resolved for; the zero value is an
// account Odea does not know, held to the free offers.
type boundAccount struct {
	local bool
	payer domain.AllowancePayer
	mode  domain.AccessMode
}

func offerAllowedForAccount(acc boundAccount, localProvs map[string]bool, provider, modelID string) bool {
	if acc.local || localProvs[strings.ToLower(strings.TrimSpace(provider))] {
		// A local account serves what it declared, whatever the prefix: on a
		// local subscription the prefix is the endpoint's id, not the
		// provider's name — only the shape is checked here (any "x/y"), the
		// declaration itself is resolved by resolveLocalAccount.
		return domain.OfferModelAllowed(domain.LocalAccountProvider, modelID, domain.AllowancePayerFree, domain.AccessModeLocal)
	}
	return domain.OfferModelAllowed(provider, modelID, acc.payer, acc.mode)
}

func offerAllowedForAccounts(localProvs map[string]bool, provider, modelID string) bool {
	return offerAllowedForAccount(boundAccount{}, localProvs, provider, modelID)
}

func ResolveArbitrableModels(installations []domain.Installation) []domain.AvailableModel {
	return ResolveArbitrableModelsWithChoices(installations, nil, nil)
}

func ResolveArbitrableModelsWithChoices(installations []domain.Installation, choices []domain.LevelModelChoice, legacy []domain.UserLevelOverride) []domain.AvailableModel {
	return ResolveArbitrableModelsForAccounts(installations, nil, choices, legacy)
}

// ResolveArbitrableModelsForAccounts resolves the models automatic selection
// may take from the known installations: installations of suspended accounts
// are left out, and when every known installation is suspended there is no
// candidate at all. With no known installation the grid alone is offered, as
// before (#732).
func ResolveArbitrableModelsForAccounts(installations []domain.Installation, accounts []domain.ToolAccount, choices []domain.LevelModelChoice, legacy []domain.UserLevelOverride) []domain.AvailableModel {
	if domain.AllKnownInstallationsSuspended(installations, accounts) {
		return nil
	}
	usable := domain.WithoutSuspendedInstallations(installations, accounts)
	return ResolveDeclaredModelsForAccounts(usable, accounts, choices, legacy)
}

// ResolveDeclaredModelsForAccounts resolves the declared (model, subscription)
// candidates of the given installations without applying any suspension: the
// levels panel lists what a suspended subscription gives too, so it reads
// installations through this.
func ResolveDeclaredModelsForAccounts(installations []domain.Installation, accounts []domain.ToolAccount, choices []domain.LevelModelChoice, legacy []domain.UserLevelOverride) []domain.AvailableModel {
	idx := indexDeclaredModels(installations, accounts)
	localProvs, knownAccs := accountsForOffers(accounts)
	ownerAccsByProv := nonLocalAccountsByProvider(accounts)
	catalog := domain.ApplyLevelChoices(domain.ExpandLocalGridModels(domain.ModelsFor(installations), accounts), choices, legacy)

	models := make([]domain.AvailableModel, 0, len(catalog))
	for _, m := range catalog {
		models = append(models, resolveCatalogEntry(idx, m, localProvs, knownAccs, ownerAccsByProv)...)
	}
	if len(models) == 0 && len(idx.installedTools) == 0 && len(idx.byTool) == 0 {
		return fallbackAllowedModels(catalog, localProvs)
	}
	return domain.WithKeyModels(models, installations, accounts, choices, legacy)
}

func resolveCatalogEntry(
	idx declaredModelIndex,
	m domain.AvailableModel,
	localProvs map[string]bool,
	knownAccs map[int64]boundAccount,
	ownerAccsByProv map[string][]int64,
) []domain.AvailableModel {
	tl := strings.ToLower(m.Tool)
	if len(idx.installedTools) > 0 && !idx.installedTools[tl] {
		return nil
	}
	prov := strings.ToLower(strings.TrimSpace(m.Account))
	if bound := idx.boundByToolProv[tl+"|"+prov]; len(bound) > 0 {
		return resolveBoundCandidates(idx, m, tl, bound, localProvs, knownAccs)
	}
	if localProvs[prov] {
		return nil
	}
	line := offeredLine{modelID: m.ID, provider: prov, allowed: func(id string) bool {
		return offerAllowedForAccounts(localProvs, m.Account, id)
	}}
	if idx.hasExplicitLinks[tl] && !idx.hasUnbound[tl] {
		if !idx.hasParallelLegacy[tl] {
			return nil
		}
		resolvedID, ok := line.matchIn(idx.capByTool[tl])
		if !ok {
			return nil
		}
		return expandUnboundCandidates(m, resolvedID, ownerAccsByProv[prov])
	}
	resolvedID, ok := idx.resolve(tl, line)
	if !ok || !line.allowed(resolvedID) {
		return nil
	}
	return expandUnboundCandidates(m, resolvedID, ownerAccsByProv[prov])
}

func resolveBoundCandidates(
	idx declaredModelIndex,
	m domain.AvailableModel,
	tl string,
	bound []int64,
	localProvs map[string]bool,
	knownAccs map[int64]boundAccount,
) []domain.AvailableModel {
	out := make([]domain.AvailableModel, 0, len(bound))
	for _, accID := range bound {
		var (
			resolvedID string
			ok         bool
		)
		line := offeredLine{modelID: m.ID, provider: strings.ToLower(strings.TrimSpace(m.Account)), allowed: func(id string) bool {
			return offerAllowedForAccount(knownAccs[accID], localProvs, m.Account, id)
		}}
		if knownAccs[accID].local {
			resolvedID, ok = idx.resolveLocalAccount(tl, accID, line)
		} else {
			resolvedID, ok = idx.resolveAccount(tl, accID, line)
		}
		if !ok || !line.allowed(resolvedID) {
			continue
		}
		cand := m
		cand.ID = resolvedID
		cand.ToolAccountID = accID
		out = append(out, cand)
	}
	return out
}

func expandUnboundCandidates(m domain.AvailableModel, resolvedID string, accountIDs []int64) []domain.AvailableModel {
	if len(accountIDs) == 0 {
		m.ID = resolvedID
		return []domain.AvailableModel{m}
	}
	out := make([]domain.AvailableModel, 0, len(accountIDs))
	for _, accID := range accountIDs {
		cand := m
		cand.ID = resolvedID
		cand.ToolAccountID = accID
		out = append(out, cand)
	}
	return out
}

func fallbackAllowedModels(catalog []domain.AvailableModel, localProvs map[string]bool) []domain.AvailableModel {
	models := make([]domain.AvailableModel, 0, len(catalog))
	for _, m := range catalog {
		if localProvs[strings.ToLower(strings.TrimSpace(m.Account))] {
			// No installation, no declaration: a local model is never offered
			// here — only a declaration by the local account itself admits one
			// (resolveLocal in the main path).
			continue
		}
		if offerAllowedForAccounts(localProvs, m.Account, m.ID) {
			models = append(models, m)
		}
	}
	return models
}
