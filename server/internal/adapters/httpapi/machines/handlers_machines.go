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

type toolChoiceDecisionMeta struct {
	decidedBy string
	decidedAt time.Time
}

type machinesOverviewIndexes struct {
	machineIDByName           map[string]int64
	choicesByMachine          map[int64]map[string]map[string]string
	toolDecisionByMachine     map[int64]map[string]toolChoiceDecisionMeta
	repoMetaByMachine         map[int64]map[string]repoOverviewChoiceMeta
	ignoredByMachine          map[int64]map[string]bool
	accountIDsByMachine       map[string][]int64
	detectedAccountsByMachine map[string]int
	accountCaps               map[int64][]byte
}

func (idx *machinesOverviewIndexes) toolDecision(machineID int64, tool string) (*string, *string) {
	if byTool := idx.toolDecisionByMachine[machineID]; byTool != nil {
		if meta, ok := byTool[httpx.ChoiceIndexKey("tool", tool)]; ok && strings.TrimSpace(meta.decidedBy) != "" {
			decidedBy := meta.decidedBy
			var decidedAt *string
			if !meta.decidedAt.IsZero() {
				formatted := meta.decidedAt.UTC().Format(time.RFC3339Nano)
				decidedAt = &formatted
			}
			return &decidedBy, decidedAt
		}
	}
	return nil, nil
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
	var readUnread []apiv3.UnreadPart

	if h.deps.DBReady && h.deps.Machines != nil {
		snap, err := h.deps.Machines.GetMachinesOverviewSnapshot(r.Context(), actor.UserID)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		// A mark that cannot be read is said so, never shown as absent.
		marksByAccount, err := h.deps.LoadAccountMarks(r.Context(), actor.UserID)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		machinesOut, allToolAccounts, readUnread = h.assembleMachinesOverview(r.Context(), actor, contextMode, now, snap, marksByAccount)
		// the snapshot and the overview read the same parts: each failed read is named once
		merged := machinesapp.NewUnreadParts(h.deps.Logger)
		merged.Add(snap.Unread...)
		merged.Add(readUnread...)
		unread = merged.List()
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

func (h *Handler) assembleMachinesOverview(ctx context.Context, actor domain.Actor, contextMode string, now time.Time, snap machinesapp.MachinesOverviewSnapshot, marksByAccount map[int64]AccountMarks) ([]machineOverviewJSON, []overviewToolAccountJSON, []apiv3.UnreadPart) {
	idx := buildOverviewMachineIndexes(snap)
	allToolAccounts := buildOverviewToolAccounts(now, snap, idx, marksByAccount)

	machinesOut := make([]machineOverviewJSON, 0, len(snap.Machines))
	var machIdx *domain.ProjectIndex // loaded on first need, under a context filter
	unread := machinesapp.NewUnreadParts(h.deps.Logger)
	for _, mr := range snap.Machines {
		detail := snap.DetailsByMachine[mr.ID]
		machinesOut = append(machinesOut, h.buildMachineOverviewJSON(ctx, actor, contextMode, now, detail, idx, &machIdx, unread))
	}

	h.applyLaunchConsentRequests(ctx, actor, machinesOut)
	applyPendingProjectCommands(actor, machinesOut, snap.PendingProjectCommands)
	unread.Add(h.applyMachineSessionsSpaceFilter(ctx, actor.UserID, contextMode, machinesOut, snap.AllOpenSessionIDs)...)
	return machinesOut, allToolAccounts, unread.List()
}

func buildOverviewMachineIndexes(snap machinesapp.MachinesOverviewSnapshot) *machinesOverviewIndexes {
	idx := &machinesOverviewIndexes{
		machineIDByName:           make(map[string]int64, len(snap.Machines)),
		choicesByMachine:          make(map[int64]map[string]map[string]string),
		toolDecisionByMachine:     make(map[int64]map[string]toolChoiceDecisionMeta),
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
		if nk == "tool" && strings.TrimSpace(c.DecidedBy) != "" {
			if idx.toolDecisionByMachine[c.MachineID] == nil {
				idx.toolDecisionByMachine[c.MachineID] = make(map[string]toolChoiceDecisionMeta)
			}
			idx.toolDecisionByMachine[c.MachineID][ck] = toolChoiceDecisionMeta{
				decidedBy: c.DecidedBy,
				decidedAt: c.DecidedAt,
			}
		}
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
			Window:      q.WindowName,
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
		stored := domain.ReadCapabilities(ta.Capabilities)
		provLabel := strings.TrimSpace(stored.ProviderLabel)
		if provLabel == "" {
			provLabel = httpx.ProviderDisplayLabel(ta.Provider)
		}
		planVal := httpx.NullableStrPtr(strings.TrimSpace(stored.Plan))
		quotaReadable := httpx.BuildQuotaReadableJSON(stored, latestMeasuredByAccount[ta.ID], now)
		accMachines, mainVal := buildOverviewToolAccountMachines(ta, stored, idx, aliasMachinesByAccount[ta.ID])

		machineNames := make([]string, 0, len(accMachines))
		for _, m := range accMachines {
			machineNames = append(machineNames, m.Machine)
		}
		stableID, localTo := domain.AccountKeyLocality(ta.Key, machineNames, httpx.DerefStrPtr(mainVal))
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
			case "identifier", "machines",
				domain.AccountBackoffKey, domain.QuotaPauseKey, domain.QuotaReadBackoffKey, domain.TrialKey:
				continue
			}
			cleanDecl[k] = v
		}

		detectedTier := domain.NormalizeBillingTier(ta.BillingTier, ta.Type)
		effectiveTier := domain.EffectiveBillingTier(detectedTier, ta.BillingTierOverride)
		access := domain.WithSubscriptionAccess(domain.ToolAccount{
			Provider: ta.Provider, Type: ta.Type, Key: ta.Key,
			AccessMode: ta.AccessMode, CredentialCustody: ta.CredentialCustody, CredentialState: ta.CredentialState,
		})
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
			AccessMode:            access.AccessMode,
			CredentialCustody:     access.CredentialCustody,
			CredentialState:       access.CredentialState,
			BillingTierOverrideAt: httpx.NullableTimeStr(ta.BillingTierOverrideAt),
			PreferredTool:         httpx.NullableStrPtr(ta.PreferredTool),
			PromptCacheTTL:        httpx.PromptCacheChoicePtr(ta.PromptCacheTTL),
			UnusedCredit:          statedUnusedCredit(ta.UnusedCredit),
			AtZero:                statedAtZero(ta.AtZero),
			CreatedAt:             ta.CreatedAt.UTC().Format(time.RFC3339Nano),
			Plan:                  planVal,
			ManualOnly:            manualOnlyIDs[ta.ID],
			Suspended:             suspendedIDs[ta.ID],
			AutoPick:              domain.EffectiveAutoPick(autoPickStates[ta.ID]),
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
	applyOverviewAttachSuggestions(now, snap, out)
	return out
}

func applyOverviewAttachSuggestions(now time.Time, snap machinesapp.MachinesOverviewSnapshot, out []overviewToolAccountJSON) {
	if len(out) < 2 {
		return
	}
	rowsByID := make(map[int64]machinesports.OverviewToolAccountRow, len(snap.ToolAccounts))
	for _, ta := range snap.ToolAccounts {
		rowsByID[ta.ID] = ta
	}
	quotasByID := make(map[int64][]domain.DuplicateQuotaWindow)
	for _, q := range snap.Quotas {
		quotasByID[q.ToolAccountID] = append(quotasByID[q.ToolAccountID], domain.DuplicateQuotaWindow{
			Scope:      q.Scope,
			Window:     q.WindowName,
			ResetsAt:   q.ResetsAt,
			MeasuredAt: q.MeasuredAt,
		})
	}
	candidates := make([]domain.DuplicateAccountCandidate, 0, len(out))
	idxByID := make(map[int64]int, len(out))
	for i, acc := range out {
		idxByID[acc.ID] = i
		row := rowsByID[acc.ID]
		machineNames := make([]string, 0, len(acc.Machines))
		confirmed := false
		for _, m := range acc.Machines {
			machineNames = append(machineNames, m.Machine)
			if m.State == domain.ToolAccountState("confirmed") {
				confirmed = true
			}
		}
		candidates = append(candidates, domain.DuplicateAccountCandidate{
			ID:               acc.ID,
			OwnerUserID:      row.OwnerUserID,
			Provider:         acc.Provider,
			Key:              row.Key,
			EffectiveTier:    acc.EffectiveBillingTier,
			Suspended:        acc.Suspended,
			ManualOnly:       acc.ManualOnly,
			StableIdentifier: acc.StableIdentifier,
			Machines:         machineNames,
			MachineConfirmed: confirmed,
			Quotas:           quotasByID[acc.ID],
		})
	}
	for _, s := range domain.DetectDuplicateAccounts(candidates, now) {
		if idx, ok := idxByID[s.SourceID]; ok {
			out[idx].AttachSuggestion = &apiv3.OverviewAttachSuggestion{
				TargetID:      s.TargetID,
				MatchedScope:  s.MatchedScope,
				MatchedWindow: s.MatchedWindow,
			}
		}
	}
}

func buildOverviewToolAccountMachines(ta machinesports.OverviewToolAccountRow, decl apiv3.Capabilities, idx *machinesOverviewIndexes, aliasMachines map[string]bool) ([]toolAccountMachineEntryJSON, *string) {
	mainName := decl.Main
	if _, ok := domain.ReadAccountMachine(decl.Machines[mainName]); !ok {
		mainName = ""
	}
	mainVal := httpx.NullableStrPtr(mainName)

	mNames := make([]string, 0, len(decl.Machines))
	for mn := range decl.Machines {
		mNames = append(mNames, mn)
	}
	sort.Strings(mNames)

	accMachines := make([]toolAccountMachineEntryJSON, 0, len(mNames))
	for _, mn := range mNames {
		machine, ok := domain.ReadAccountMachine(decl.Machines[mn])
		if !ok {
			continue
		}
		entry, st := buildToolAccountMachineEntry(ta, mn, machine, decl, idx, aliasMachines[mn])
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

func buildToolAccountMachineEntry(ta machinesports.OverviewToolAccountRow, mn string, machine apiv3.AccountMachine, decl apiv3.Capabilities, idx *machinesOverviewIndexes, attached bool) (toolAccountMachineEntryJSON, string) {
	toolsList := make([]string, 0)
	var rawTools []json.RawMessage
	// Tools that are not a list give none.
	_ = json.Unmarshal(machine.Tools, &rawTools)
	for _, rtItem := range rawTools {
		var s string
		if json.Unmarshal(rtItem, &s) == nil && s != "" {
			toolsList = append(toolsList, s)
		}
	}
	entryKey := machine.Key
	if entryKey == "" {
		entryKey = ta.Key
	}
	st := httpx.NormalizeInventoryState(machine.State)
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
	if v := httpx.DecodeJSONStringPtr(machine.SeenAt); v != nil && *v != "" {
		entry.SeenAt = v
	}
	if v := httpx.DecodeJSONStringPtr(machine.Error); v != nil && *v != "" {
		entry.Error = v
	}
	if ec := domain.ExtractMachineErrorCode(machine, decl); ec != "" {
		entry.ErrorCode = &ec
	}
	return entry, st
}

// NormalizeInstallationDeclarationModels normalizes installation model
// declarations and computes ranks. The normalized list is nil when no entry is
// a model object with an identifier.
func NormalizeInstallationDeclarationModels(declared []json.RawMessage, tool string) (json.RawMessage, map[string]modelDescriptionJSON) {
	descs := make(map[string]modelDescriptionJSON)
	normalized := make([]installationModelJSON, 0, len(declared))
	for _, item := range declared {
		var m apiv3.StoredModel
		if _, ok := apiv3.DecodeObject(item, &m); !ok {
			continue
		}
		id := strings.TrimSpace(m.ID)
		if id == "" {
			continue
		}
		entry := installationModelJSON{ID: id}
		var def bool
		if m.Default != nil && json.Unmarshal(m.Default, &def) == nil {
			entry.Default = &def
		}
		if m.Window != nil && string(m.Window) != "null" {
			entry.Window = m.Window
		}
		normalized = append(normalized, entry)
		descs[id] = modelDescriptionJSON{Rank: domain.ModelRank(tool, id)}
	}
	if len(normalized) == 0 {
		return nil, descs
	}
	b, err := json.Marshal(normalized)
	if err != nil {
		return nil, descs
	}
	return b, descs
}

func statedUnusedCredit(credit apiv3.UnusedCredit) *apiv3.UnusedCredit {
	if !credit.Valid() {
		return nil
	}
	return &credit
}

func statedAtZero(atZero apiv3.AtZero) *apiv3.AtZero {
	if !atZero.Valid() {
		return nil
	}
	return &atZero
}
