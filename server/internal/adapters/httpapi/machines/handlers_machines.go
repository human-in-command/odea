package machines

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type repoOverviewChoiceMeta struct {
	explicitDetected bool
	requestedName    string
}

type machinesOverviewIndexes struct {
	machineIDByName           map[string]int64
	choicesByMachine          map[int64]map[string]map[string]string
	repoMetaByMachine         map[int64]map[string]repoOverviewChoiceMeta
	ignoredByMachine          map[int64]map[string]bool
	accountIDsByMachine       map[string][]int64
	detectedAccountsByMachine map[string]int
	accountCaps               map[int64][]byte
}

func (idx *machinesOverviewIndexes) chosenState(machineID int64, kind, key string) string {
	if mc := idx.choicesByMachine[machineID]; mc != nil {
		if km := mc[kind]; km != nil {
			if st, ok := km[httpx.ChoiceIndexKey(kind, key)]; ok {
				return st
			}
		}
	}
	return "detected"
}

func (idx *machinesOverviewIndexes) hasExplicitDetectedRepoChoice(machineID int64, key string) bool {
	if rm := idx.repoMetaByMachine[machineID]; rm != nil {
		return rm[httpx.ChoiceIndexKey("repository", key)].explicitDetected
	}
	return false
}

func (idx *machinesOverviewIndexes) repoRequestedName(machineID int64, key string) string {
	if rm := idx.repoMetaByMachine[machineID]; rm != nil {
		return rm[httpx.ChoiceIndexKey("repository", key)].requestedName
	}
	return ""
}

func (h *Handler) handleMachinesParity(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	contextMode, err := h.deps.Reads.ContextModeParam(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	machinesOut := make([]machineOverviewJSON, 0)
	allToolAccounts := make([]overviewToolAccountJSON, 0)
	var unread []apiv3.UnreadPart

	if h.deps.DBReady && h.deps.Machines != nil {
		snap, err := h.deps.Machines.GetMachinesOverviewSnapshot(r.Context(), actor.PlatformAdmin, actor.UserID)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		// A mark that cannot be read is said so, never shown as absent.
		marksByAccount, err := h.deps.LoadAccountMarks(r.Context(), actor.UserID, actor.PlatformAdmin)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		machinesOut, allToolAccounts = h.assembleMachinesOverview(r.Context(), actor, contextMode, now, snap, marksByAccount)
		unread = snap.Unread
		loads, loadFailed := h.machinesLoad(r.Context(), now, snap)
		for i := range machinesOut {
			machinesOut[i].Load = loads[machinesOut[i].ID]
		}
		if loadFailed {
			unread = append(unread, apiv3.UnreadPartMachineLoad)
		}
	}

	httpx.WriteJSON(w, http.StatusOK, machinesOverviewResponseJSON{
		VocabularyVersion: 2,
		Now:               now.Format(time.RFC3339Nano),
		Machines:          machinesOut,
		ToolAccounts:      allToolAccounts,
		Unread:            unread,
	})
}

func (h *Handler) assembleMachinesOverview(ctx context.Context, actor domain.Actor, contextMode string, now time.Time, snap machinesapp.MachinesOverviewSnapshot, marksByAccount map[int64]AccountMarks) ([]machineOverviewJSON, []overviewToolAccountJSON) {
	idx := buildOverviewMachineIndexes(snap)
	allToolAccounts := buildOverviewToolAccounts(now, snap, idx, marksByAccount)

	machinesOut := make([]machineOverviewJSON, 0, len(snap.Machines))
	var machIdx *domain.ProjectIndex // loaded on first need, under a context filter
	for _, mr := range snap.Machines {
		detail := snap.DetailsByMachine[mr.ID]
		machinesOut = append(machinesOut, h.buildMachineOverviewJSON(ctx, actor, contextMode, now, detail, idx, &machIdx))
	}

	h.applyMachineSessionsSpaceFilter(ctx, actor.UserID, contextMode, machinesOut, snap.AllOpenSessionIDs)
	return machinesOut, allToolAccounts
}

func buildOverviewMachineIndexes(snap machinesapp.MachinesOverviewSnapshot) *machinesOverviewIndexes {
	idx := &machinesOverviewIndexes{
		machineIDByName:           make(map[string]int64, len(snap.Machines)),
		choicesByMachine:          make(map[int64]map[string]map[string]string),
		repoMetaByMachine:         make(map[int64]map[string]repoOverviewChoiceMeta),
		ignoredByMachine:          make(map[int64]map[string]bool),
		accountIDsByMachine:       make(map[string][]int64),
		detectedAccountsByMachine: make(map[string]int),
		accountCaps:               make(map[int64][]byte, len(snap.ToolAccounts)),
	}
	for _, mr := range snap.Machines {
		idx.machineIDByName[mr.Name] = mr.ID
	}
	for _, c := range snap.Choices {
		nk := httpx.NormalizeInventoryKind(c.Kind)
		ns := httpx.NormalizeInventoryState(c.State)
		if idx.choicesByMachine[c.MachineID] == nil {
			idx.choicesByMachine[c.MachineID] = make(map[string]map[string]string)
		}
		if idx.choicesByMachine[c.MachineID][nk] == nil {
			idx.choicesByMachine[c.MachineID][nk] = make(map[string]string)
		}
		// Path kinds are indexed by their RepoPathKey: two spellings of one
		// Windows folder are one row, the latest decision wins (ORDER BY).
		ck := httpx.ChoiceIndexKey(nk, c.Key)
		idx.choicesByMachine[c.MachineID][nk][ck] = ns
		if nk == "repository" {
			if idx.repoMetaByMachine[c.MachineID] == nil {
				idx.repoMetaByMachine[c.MachineID] = make(map[string]repoOverviewChoiceMeta)
			}
			var reqName string
			if c.RequestedName != nil {
				reqName = strings.TrimSpace(*c.RequestedName)
			}
			idx.repoMetaByMachine[c.MachineID][ck] = repoOverviewChoiceMeta{
				explicitDetected: ns == "detected",
				requestedName:    reqName,
			}
		}
	}
	for _, ig := range snap.IgnoredRepos {
		if idx.ignoredByMachine[ig.MachineID] == nil {
			idx.ignoredByMachine[ig.MachineID] = make(map[string]bool)
		}
		idx.ignoredByMachine[ig.MachineID][domain.RepoPathKey(ig.Key)] = true
	}
	return idx
}

func buildOverviewAccountChoices(rows []machinesports.OverviewToolAccountChoiceRow) (map[int64]bool, map[int64]bool, map[int64]string) {
	manualOnlyIDs := make(map[int64]bool)
	suspendedIDs := make(map[int64]bool)
	autoPickStates := make(map[int64]string)
	for _, row := range rows {
		switch row.Kind {
		case "suspended":
			if row.State == "confirmed" {
				suspendedIDs[row.ToolAccountID] = true
			}
		case "auto_pick":
			autoPickStates[row.ToolAccountID] = row.State
		default:
			if row.State == "confirmed" {
				manualOnlyIDs[row.ToolAccountID] = true
			}
		}
	}
	return manualOnlyIDs, suspendedIDs, autoPickStates
}

func buildOverviewQuotas(rows []machinesports.OverviewQuotaRow) (map[int64][]overviewQuotaJSON, map[int64]*time.Time, []domain.QuotaWindow) {
	quotasByAccount := make(map[int64][]overviewQuotaJSON)
	latestMeasuredByAccount := make(map[int64]*time.Time)
	var quotaWindows []domain.QuotaWindow
	for _, q := range rows {
		quotaWindows = append(quotaWindows, domain.QuotaWindow{ToolAccountID: q.ToolAccountID, Utilization: q.Utilization, ResetsAt: q.ResetsAt})
		if prev := latestMeasuredByAccount[q.ToolAccountID]; prev == nil || q.MeasuredAt.After(*prev) {
			t := q.MeasuredAt.UTC()
			latestMeasuredByAccount[q.ToolAccountID] = &t
		}
		normRel := httpx.NormalizeQuotaReliability(q.Reliability)
		unit := "percent"
		winLower := strings.ToLower(q.WindowName)
		if strings.HasPrefix(winLower, "solde") || strings.HasPrefix(winLower, "balance") {
			unit = "amount"
		}
		quotasByAccount[q.ToolAccountID] = append(quotasByAccount[q.ToolAccountID], overviewQuotaJSON{
			Scope:       q.Scope,
			Window:      httpx.NormalizeQuotaWindow(q.WindowName),
			Utilization: q.Utilization,
			Unit:        unit,
			ResetsAt:    httpx.NullableTimeStr(q.ResetsAt),
			MeasuredAt:  q.MeasuredAt.UTC().Format(time.RFC3339Nano),
			Source:      q.Source,
			Reliability: normRel,
			Official:    normRel == "official",
			Machine:     httpx.DerefStrPtr(q.Machine),
		})
	}
	return quotasByAccount, latestMeasuredByAccount, quotaWindows
}

func buildOverviewAliases(rows []machinesports.OverviewAccountAliasRow) (map[int64][]overviewAliasJSON, map[int64]map[string]bool) {
	aliasesByAccount := make(map[int64][]overviewAliasJSON)
	aliasMachinesByAccount := make(map[int64]map[string]bool)
	for _, al := range rows {
		aliasesByAccount[al.ToolAccountID] = append(aliasesByAccount[al.ToolAccountID], overviewAliasJSON{
			Machine: al.Machine,
			SetAt:   al.SetAt.UTC().Format(time.RFC3339Nano),
			SetBy:   al.SetByUser,
		})
		if aliasMachinesByAccount[al.ToolAccountID] == nil {
			aliasMachinesByAccount[al.ToolAccountID] = make(map[string]bool)
		}
		aliasMachinesByAccount[al.ToolAccountID][al.Machine] = true
	}
	return aliasesByAccount, aliasMachinesByAccount
}

func buildOverviewToolAccounts(now time.Time, snap machinesapp.MachinesOverviewSnapshot, idx *machinesOverviewIndexes, marksByAccount map[int64]AccountMarks) []overviewToolAccountJSON {
	manualOnlyIDs, suspendedIDs, autoPickStates := buildOverviewAccountChoices(snap.AccountChoices)
	quotasByAccount, latestMeasuredByAccount, quotaWindows := buildOverviewQuotas(snap.Quotas)
	aliasesByAccount, aliasMachinesByAccount := buildOverviewAliases(snap.AccountAliases)

	out := make([]overviewToolAccountJSON, 0, len(snap.ToolAccounts))
	for _, ta := range snap.ToolAccounts {
		idx.accountCaps[ta.ID] = ta.Capabilities
		var decl map[string]json.RawMessage
		if len(ta.Capabilities) > 0 {
			_ = json.Unmarshal(ta.Capabilities, &decl)
		}
		provLabel := httpx.StringFromRawMap(decl, "provider_libelle", "provider_label")
		if provLabel == "" {
			provLabel = httpx.ProviderDisplayLabel(ta.Provider)
		}
		planVal := httpx.NullableStrPtr(httpx.StringFromRawMap(decl, "plan"))
		quotaReadable := httpx.BuildQuotaReadableJSON(decl, latestMeasuredByAccount[ta.ID], now)
		accMachines, mainVal := buildOverviewToolAccountMachines(ta, decl, idx, aliasMachinesByAccount[ta.ID])

		localTo := httpx.LocalMachineFromAccountKey(ta.Key)
		stableID := ta.Key != "" && localTo == nil && !strings.Contains(ta.Key, ":ancien:")
		attachedList := aliasesByAccount[ta.ID]
		if attachedList == nil {
			attachedList = make([]overviewAliasJSON, 0)
		}
		quotasList := quotasByAccount[ta.ID]
		if quotasList == nil {
			quotasList = make([]overviewQuotaJSON, 0)
		}
		cleanDecl := make(map[string]json.RawMessage)
		for k, v := range decl {
			switch k {
			case "identifiant", "identifier", "postes", "machines", "recul",
				domain.AccountBackoffKey, domain.QuotaReadBackoffKey:
				continue
			}
			cleanDecl[k] = v
		}

		detectedTier := domain.NormalizeBillingTier(ta.BillingTier, ta.Type)
		effectiveTier := domain.EffectiveBillingTier(detectedTier, ta.BillingTierOverride)
		out = append(out, overviewToolAccountJSON{
			ID:                    ta.ID,
			Provider:              ta.Provider,
			ProviderLabel:         provLabel,
			Label:                 ta.Label,
			Type:                  domain.ToolAccountType(ta.Type),
			BillingTier:           effectiveTier,
			DetectedBillingTier:   detectedTier,
			BillingTierOverride:   httpx.SessionBillingTierPtr(ta.BillingTierOverride),
			EffectiveBillingTier:  effectiveTier,
			BillingTierOverrideAt: httpx.NullableTimeStr(ta.BillingTierOverrideAt),
			PreferredTool:         httpx.NullableStrPtr(ta.PreferredTool),
			CreatedAt:             ta.CreatedAt.UTC().Format(time.RFC3339Nano),
			Plan:                  planVal,
			ManualOnly:            manualOnlyIDs[ta.ID],
			Suspended:             suspendedIDs[ta.ID],
			AutoPick:              domain.EffectiveAutoPick(autoPickStates[ta.ID], effectiveTier),
			FillingKnown: domain.FillingKnown(
				domain.ToolAccount{ID: ta.ID, Provider: ta.Provider, Type: ta.Type, Capabilities: ta.Capabilities},
				quotaWindows,
				now,
			),
			ZDR:              marksByAccount[ta.ID].ZDR.Wire(),
			Supervised:       marksByAccount[ta.ID].Supervised,
			StableIdentifier: stableID,
			LocalTo:          localTo,
			Main:             mainVal,
			QuotaReadable:    quotaReadable,
			Machines:         accMachines,
			Attached:         attachedList,
			Quotas:           quotasList,
			Declaration:      cleanDecl,
		})
	}
	return out
}

func buildOverviewToolAccountMachines(ta machinesports.OverviewToolAccountRow, decl map[string]json.RawMessage, idx *machinesOverviewIndexes, aliasMachines map[string]bool) ([]toolAccountMachineEntryJSON, *string) {
	machinesMap := httpx.RawSubMap(decl, "postes")
	if machinesMap == nil {
		machinesMap = httpx.RawSubMap(decl, "machines")
	}
	mainName := httpx.StringFromRawMap(decl, "principale", "main")
	if mainName != "" {
		if _, ok := machinesMap[mainName]; !ok {
			mainName = ""
		} else {
			var probe map[string]json.RawMessage
			if err := json.Unmarshal(machinesMap[mainName], &probe); err != nil || probe == nil {
				mainName = ""
			}
		}
	}
	mainVal := httpx.NullableStrPtr(mainName)

	mNames := make([]string, 0, len(machinesMap))
	for mn := range machinesMap {
		mNames = append(mNames, mn)
	}
	sort.Strings(mNames)

	accMachines := make([]toolAccountMachineEntryJSON, 0, len(mNames))
	for _, mn := range mNames {
		var pm map[string]json.RawMessage
		if err := json.Unmarshal(machinesMap[mn], &pm); err != nil || pm == nil {
			continue
		}
		entry, st := buildToolAccountMachineEntry(ta, mn, pm, decl, idx, aliasMachines[mn])
		accMachines = append(accMachines, entry)
		if mainName == "" || mn == mainName {
			idx.accountIDsByMachine[mn] = append(idx.accountIDsByMachine[mn], ta.ID)
			if st == "detected" {
				idx.detectedAccountsByMachine[mn]++
			}
		}
	}
	return accMachines, mainVal
}

func buildToolAccountMachineEntry(ta machinesports.OverviewToolAccountRow, mn string, pm, decl map[string]json.RawMessage, idx *machinesOverviewIndexes, attached bool) (toolAccountMachineEntryJSON, string) {
	toolsList := make([]string, 0)
	rawTools, okTools := httpx.RawMessageList(pm, "outils")
	if !okTools {
		rawTools, _ = httpx.RawMessageList(pm, "tools")
	}
	for _, rtItem := range rawTools {
		var s string
		if json.Unmarshal(rtItem, &s) == nil && s != "" {
			toolsList = append(toolsList, s)
		}
	}
	entryKey := httpx.StringFromRawMap(pm, "cle", "key")
	if entryKey == "" {
		entryKey = ta.Key
	}
	st := httpx.NormalizeInventoryState(httpx.StringFromRawMap(pm, "etat", "state"))
	if mid, ok := idx.machineIDByName[mn]; ok {
		if mc := idx.choicesByMachine[mid]; mc != nil && mc["tool_account"] != nil {
			if cs, found := mc["tool_account"][entryKey]; found {
				st = cs
			} else if cs, found := mc["tool_account"][strconv.FormatInt(ta.ID, 10)]; found {
				st = cs
			}
		}
	}
	entry := toolAccountMachineEntryJSON{
		Machine:  mn,
		Tools:    toolsList,
		State:    domain.ToolAccountState(st),
		Attached: attached,
	}
	if v := httpx.StringFromRawMap(pm, "vu_le", "seen_at"); v != "" {
		entry.SeenAt = &v
	}
	if v := httpx.StringFromRawMap(pm, "erreur", "error"); v != "" {
		entry.Error = &v
	}
	if ec := domain.ExtractMachineErrorCode(httpx.DecodeDeclarationObject(pm), httpx.DecodeDeclarationObject(decl)); ec != "" {
		entry.ErrorCode = &ec
	}
	return entry, st
}

// NormalizeInstallationDeclarationModels normalizes installation model declarations and computes ranks.
func NormalizeInstallationDeclarationModels(declMap map[string]json.RawMessage, tool string) map[string]modelDescriptionJSON {
	descs := make(map[string]modelDescriptionJSON)
	if declMap == nil {
		return descs
	}
	rawList, okModels := httpx.RawMessageList(declMap, "models")
	if !okModels {
		rawList, _ = httpx.RawMessageList(declMap, "modeles")
	}
	if len(rawList) == 0 {
		return descs
	}
	normalized := make([]installationModelJSON, 0, len(rawList))
	for _, item := range rawList {
		var m map[string]json.RawMessage
		if json.Unmarshal(item, &m) != nil || m == nil {
			continue
		}
		id := strings.TrimSpace(httpx.StringFromRawMap(m, "id"))
		if id == "" {
			continue
		}
		entry := installationModelJSON{ID: id}
		var def bool
		if rawDef, ok := m["default"]; ok && json.Unmarshal(rawDef, &def) == nil {
			entry.Default = &def
		} else if rawDef, ok := m["defaut"]; ok && json.Unmarshal(rawDef, &def) == nil {
			entry.Default = &def
		}
		if w, ok := m["window"]; ok && string(w) != "null" {
			entry.Window = w
		} else if w, ok := m["fenetre"]; ok && string(w) != "null" {
			entry.Window = w
		}
		normalized = append(normalized, entry)
		descs[id] = modelDescriptionJSON{Rank: domain.ModelRank(tool, id)}
	}
	if len(normalized) > 0 {
		if b, err := json.Marshal(normalized); err == nil {
			declMap["models"] = b
		}
	}
	return descs
}
