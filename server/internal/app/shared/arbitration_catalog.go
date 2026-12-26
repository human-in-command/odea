package shared

import (
	"strconv"
	"strings"

	"odea/server/internal/domain"
)

type declaredModelIndex struct {
	installedTools    map[string]bool
	byTool            map[string]map[string]string
	capByTool         map[string]map[string]string
	byToolProv        map[string]map[string]string
	byToolAcc         map[string]map[string]string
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
		byTool:            make(map[string]map[string]string, len(installations)),
		capByTool:         make(map[string]map[string]string, len(installations)),
		byToolProv:        make(map[string]map[string]string),
		byToolAcc:         make(map[string]map[string]string),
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

func addDeclaredIDsForToolAcc(dst map[string]map[string]string, tl, norm string, accountID int64, ids []string) {
	addDeclaredIDs(dst, toolAccKey(tl, accountID), ids)
	if norm != "" && norm != tl {
		addDeclaredIDs(dst, toolAccKey(norm, accountID), ids)
	}
}

func addDeclaredIDsForTool(dst map[string]map[string]string, tl, norm string, ids []string) {
	addDeclaredIDs(dst, tl, ids)
	if norm != "" && norm != tl {
		addDeclaredIDs(dst, norm, ids)
	}
}

func addDeclaredIDsForToolProv(dst map[string]map[string]string, tl, norm, prov string, ids []string) {
	addDeclaredIDs(dst, tl+"|"+prov, ids)
	if norm != "" && norm != tl {
		addDeclaredIDs(dst, norm+"|"+prov, ids)
	}
}

func addDeclaredIDs(dst map[string]map[string]string, key string, ids []string) {
	if len(ids) == 0 {
		return
	}
	if dst[key] == nil {
		dst[key] = make(map[string]string, len(ids))
	}
	for _, id := range ids {
		low := strings.ToLower(id)
		if _, exists := dst[key][low]; !exists {
			dst[key][low] = id
		}
		if bare := domain.BareModelID(id); bare != "" && bare != low {
			if _, exists := dst[key][bare]; !exists {
				dst[key][bare] = id
			}
		}
		// The canonical family name keys a `:free` declared id by the bare
		// grid name that ranks it (e.g. grid "glm-5.3" for the declared
		// "kilo/z-ai/glm-5.3:free"): CanonicalModelID drops the variant
		// suffix the grid line cannot carry.
		if canon := domain.CanonicalModelID(id); canon != "" && canon != low && canon != domain.BareModelID(id) {
			if _, exists := dst[key][canon]; !exists {
				dst[key][canon] = id
			}
		}
	}
}

// MatchDeclaredModel checks whether modelID is present in declared (built by
// BuildDeclaredModelMap), checking exact match, BareModelID, and
// -medium/-high/-low suffix resolution.
func MatchDeclaredModel(declared map[string]string, modelID string) (string, bool) {
	if len(declared) == 0 {
		return "", false
	}
	low := strings.ToLower(strings.TrimSpace(modelID))
	if low == "" {
		return "", false
	}
	if exact, ok := declared[low]; ok {
		return exact, true
	}
	bare := domain.BareModelID(modelID)
	if bare != "" && bare != low {
		if exact, ok := declared[bare]; ok {
			return exact, true
		}
	}
	for _, suffix := range []string{"-medium", "-high", "-low"} {
		if exact, ok := declared[low+suffix]; ok {
			return exact, true
		}
		if bare != "" && bare != low {
			if exact, ok := declared[bare+suffix]; ok {
				return exact, true
			}
		}
	}
	return "", false
}

// resolveLocalAccount: resolution for one LOCAL subscription — only the models
// that specific account declares on the installation (byToolAcc), never another
// local or remote account's declarations.
func (idx declaredModelIndex) resolveLocalAccount(toolLower string, accountID int64, modelID string) (string, bool) {
	declared := idx.byToolAcc[toolAccKey(toolLower, accountID)]
	if len(declared) == 0 {
		return "", false
	}
	return MatchDeclaredModel(declared, modelID)
}

func (idx declaredModelIndex) resolveAccount(toolLower string, accountID int64, modelID string) (string, bool) {
	if declared := idx.byToolAcc[toolAccKey(toolLower, accountID)]; len(declared) > 0 {
		return MatchDeclaredModel(declared, modelID)
	}
	if declared := idx.capByTool[toolLower]; len(declared) > 0 {
		return MatchDeclaredModel(declared, modelID)
	}
	declared := idx.byTool[toolLower]
	if len(declared) == 0 {
		if len(idx.byTool) > 0 {
			return "", false
		}
		return modelID, true
	}
	return MatchDeclaredModel(declared, modelID)
}

func (idx declaredModelIndex) resolve(toolLower, provLower, modelID string) (string, bool) {
	if provLower != "" {
		if declared := idx.byToolProv[toolLower+"|"+provLower]; len(declared) > 0 {
			return MatchDeclaredModel(declared, modelID)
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
		return modelID, true
	}
	return MatchDeclaredModel(declared, modelID)
}

func localAccountSets(accounts []domain.ToolAccount) (map[string]bool, map[int64]bool) {
	localProvs := map[string]bool{"local": true}
	localAccs := make(map[int64]bool)
	for _, acc := range accounts {
		if domain.EffectiveAccountBillingTier(acc) != domain.BillingTierLocal {
			continue
		}
		localAccs[acc.ID] = true
		if prov := strings.ToLower(strings.TrimSpace(acc.Provider)); prov != "" {
			localProvs[prov] = true
		}
	}
	return localProvs, localAccs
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

func offerAllowedForAccount(isLocal bool, localProvs map[string]bool, provider, modelID string) bool {
	if isLocal || localProvs[strings.ToLower(strings.TrimSpace(provider))] {
		// A local account serves what it declared, whatever the prefix: on a
		// local subscription the prefix is the endpoint's id, not the
		// provider's name — only the shape is checked here (any "x/y"), the
		// declaration itself is resolved by resolveLocalAccount.
		return domain.OfferModelAllowed("local", modelID)
	}
	return domain.OfferModelAllowed(provider, modelID)
}

func offerAllowedForAccounts(localProvs map[string]bool, provider, modelID string) bool {
	return offerAllowedForAccount(false, localProvs, provider, modelID)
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
	localProvs, localAccs := localAccountSets(accounts)
	ownerAccsByProv := nonLocalAccountsByProvider(accounts)
	catalog := domain.ApplyLevelChoices(domain.ExpandLocalGridModels(domain.ModelsFor(installations), accounts), choices, legacy)

	models := make([]domain.AvailableModel, 0, len(catalog))
	for _, m := range catalog {
		models = append(models, resolveCatalogEntry(idx, m, localProvs, localAccs, ownerAccsByProv)...)
	}
	if len(models) == 0 && len(idx.installedTools) == 0 && len(idx.byTool) == 0 {
		return fallbackAllowedModels(catalog, localProvs)
	}
	return models
}

func resolveCatalogEntry(
	idx declaredModelIndex,
	m domain.AvailableModel,
	localProvs map[string]bool,
	localAccs map[int64]bool,
	ownerAccsByProv map[string][]int64,
) []domain.AvailableModel {
	tl := strings.ToLower(m.Tool)
	if len(idx.installedTools) > 0 && !idx.installedTools[tl] {
		return nil
	}
	prov := strings.ToLower(strings.TrimSpace(m.Account))
	if bound := idx.boundByToolProv[tl+"|"+prov]; len(bound) > 0 {
		return resolveBoundCandidates(idx, m, tl, bound, localProvs, localAccs)
	}
	if localProvs[prov] {
		return nil
	}
	if idx.hasExplicitLinks[tl] && !idx.hasUnbound[tl] {
		if !idx.hasParallelLegacy[tl] {
			return nil
		}
		resolvedID, ok := MatchDeclaredModel(idx.capByTool[tl], m.ID)
		if !ok || !offerAllowedForAccounts(localProvs, m.Account, resolvedID) {
			return nil
		}
		return expandUnboundCandidates(m, resolvedID, ownerAccsByProv[prov])
	}
	resolvedID, ok := idx.resolve(tl, prov, m.ID)
	if !ok || !offerAllowedForAccounts(localProvs, m.Account, resolvedID) {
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
	localAccs map[int64]bool,
) []domain.AvailableModel {
	out := make([]domain.AvailableModel, 0, len(bound))
	for _, accID := range bound {
		var (
			resolvedID string
			ok         bool
		)
		if localAccs[accID] {
			resolvedID, ok = idx.resolveLocalAccount(tl, accID, m.ID)
		} else {
			resolvedID, ok = idx.resolveAccount(tl, accID, m.ID)
		}
		if !ok || !offerAllowedForAccount(localAccs[accID], localProvs, m.Account, resolvedID) {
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
