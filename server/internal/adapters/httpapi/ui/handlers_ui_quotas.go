package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// quotaDedupEntry is the best deduplicated reading of one (account, scope, window).
type quotaDedupEntry struct {
	measuredAt time.Time
	util       float64
	hasUtil    bool
	payload    quotaWindowItem
}

// quotaAccount bundles one scanned account row with its derived data.
type quotaAccount struct {
	entry               *quotaAccountItem
	caps                apiv3.Capabilities
	pauseCaps           []byte
	provider            string
	billingTierOverride domain.BillingTier
	allowances          []domain.SubscriptionAllowance
	marks               accountMarks
	toolChoices         map[string][]domain.InventoryChoice
	subscription        domain.ToolAccount
	shareRead           bool
	shareless           bool
}

func newQuotaAccountEntry(s uiports.UIQuotaAccountRow, caps apiv3.Capabilities) *quotaAccountItem {
	provLabel := httpx.ProviderDisplayLabel(s.Provider)
	if pl := caps.ProviderLabel; strings.TrimSpace(pl) != "" {
		provLabel = pl
	}
	var planVal *string
	if p := caps.Plan; strings.TrimSpace(p) != "" {
		planVal = &p
	}
	detectedTier := domain.DerivedBillingTierFromAllowances(domain.ToolAccount{
		ID:          s.ID,
		Provider:    s.Provider,
		Type:        string(s.Type),
		BillingTier: s.BillingTier,
		Allowances:  s.Allowances,
	})
	effectiveTier := domain.EffectiveBillingTier(detectedTier, s.BillingTierOverride)
	var creditPerMonth *float64
	if s.CreditPerMonthUSD > 0 {
		creditPerMonth = &s.CreditPerMonthUSD
	}
	return &quotaAccountItem{
		CreditPerMonthUSD:     creditPerMonth,
		ID:                    s.ID,
		Provider:              s.Provider,
		ProviderLabel:         provLabel,
		Label:                 s.Label,
		Type:                  s.Type,
		BillingTier:           effectiveTier,
		DetectedBillingTier:   detectedTier,
		BillingTierOverride:   httpx.SessionBillingTierPtr(s.BillingTierOverride),
		EffectiveBillingTier:  effectiveTier,
		BillingTierOverrideAt: httpx.NullableTimeStr(s.BillingTierOverrideAt),
		PreferredTool:         httpx.NullableStrPtr(s.PreferredTool),
		PromptCacheTTL:        httpx.PromptCacheChoicePtr(s.PromptCacheTTL),
		CreditRenewsOn:        httpx.NullableStrPtr(s.CreditRenewsOn),
		Key:                   s.Key,
		Plan:                  planVal,
		ManualOnly:            s.ManualOnly,
		Suspended:             s.Suspended,
		AutoPick:              domain.EffectiveAutoPick(s.AutoPickState),
		Machines:              httpx.ExtractAccountMachinesJSON(caps),
		Quotas:                make([]quotaWindowItem, 0),
		Windows:               make([]quotaWindowItem, 0),
		Allowances:            make([]quotaAllowanceItem, 0),
	}
}

func (h *Handler) loadQuotaAccounts(ctx context.Context, userID int64) ([]quotaAccount, error) {
	rows, err := h.deps.UI.ListUIQuotaAccounts(ctx, userID)
	if err != nil {
		return nil, err
	}
	accounts := make([]quotaAccount, 0, len(rows))
	for _, s := range rows {
		if domain.IsHiddenDefaultAccount(s.Provider, s.Key, string(s.Type)) {
			continue
		}
		caps := domain.ReadCapabilities(s.CapabilitiesRaw)
		subscription := domain.WithSubscriptionAccess(domain.ToolAccount{
			ID: s.ID, Provider: s.Provider, Type: string(s.Type), Key: s.Key, Label: s.Label,
			AccessMode: s.AccessMode, CredentialCustody: s.CredentialCustody, CredentialState: s.CredentialState,
			BillingTier: domain.NormalizeBillingTier(s.BillingTier, string(s.Type)), BillingTierOverride: s.BillingTierOverride,
			Allowances: s.Allowances, Capabilities: s.CapabilitiesRaw,
			UnusedCredit: s.UnusedCredit, AtZero: s.AtZero,
			CreditPerMonthUSD: s.CreditPerMonthUSD, CreditRenewsOn: s.CreditRenewsOn,
		})
		subscription.RemainderUnreadable = !domain.RemainderReadable(subscription, s.ShareRead, s.Shareless)
		entry := newQuotaAccountEntry(s, caps)
		entry.AccessMode, entry.CredentialCustody = subscription.AccessMode, subscription.CredentialCustody
		entry.CredentialState = subscription.CredentialState
		entry.CredentialFingerprint = httpx.NullableStrPtr(s.CredentialFingerprint)
		entry.CredentialUpdatedAt = httpx.NullableTimeStr(s.CredentialUpdatedAt)
		entry.KeyEntrustment = quotaKeyEntrustmentJSON(s.KeyEntrustment)
		accounts = append(accounts, quotaAccount{
			entry:               entry,
			subscription:        subscription,
			caps:                caps,
			pauseCaps:           domain.PauseCapabilities(subscription),
			provider:            s.Provider,
			billingTierOverride: s.BillingTierOverride,
			allowances:          s.Allowances,
			marks:               s.Marks,
			toolChoices:         s.ToolChoices,
			shareRead:           s.ShareRead,
			shareless:           s.Shareless,
		})
	}
	return accounts, nil
}

func quotaWindowCandidate(row uiports.UIQuotaWindowRow, now time.Time) (string, quotaDedupEntry) {
	util, resetsAt, measuredAt := row.Utilization, row.ResetsAt, row.MeasuredAt
	normScope := strings.ToLower(strings.TrimSpace(row.Scope))
	normWin := row.WindowName
	normRel := httpx.NormalizeReliability(row.Reliability)
	var uVal float64
	hasUtil := util != nil
	if hasUtil {
		uVal = *util
	}
	return normScope + "\x00" + normWin, quotaDedupEntry{
		measuredAt: measuredAt.UTC(),
		util:       uVal,
		hasUtil:    hasUtil,
		payload: quotaWindowItem{
			Scope:       normScope,
			Window:      normWin,
			Utilization: util,
			Unit:        domain.QuotaUnit(httpx.QuotaUnit(normWin)),
			Official:    normRel == "official",
			ResetsAt:    httpx.NullableTimeStr(resetsAt),
			MeasuredAt:  measuredAt.UTC().Format(time.RFC3339Nano),
			Source:      row.Source,
			Reliability: domain.QuotaReliability(normRel),
			Machine:     httpx.DerefStrPtr(row.Machine),
			Level:       domain.QuotaLevelOf(domain.QuotaShare(normWin, util)),
			Outdated:    domain.QuotaOutdated(measuredAt, now),
			Used:        row.Used,
			Limit:       row.Limit,
		},
	}
}

func betterQuotaWindow(candidate, prev quotaDedupEntry) bool {
	return candidate.measuredAt.After(prev.measuredAt) ||
		(candidate.measuredAt.Equal(prev.measuredAt) && candidate.hasUtil && (!prev.hasUtil || candidate.util > prev.util))
}

type loadedQuotaWindows struct {
	dedupByAcc map[int64]map[string]quotaDedupEntry
	dedupOrder map[int64][]string
	shareRead  map[int64]bool
	shareless  map[int64]bool
}

func (h *Handler) loadQuotaWindows(ctx context.Context, userID int64, now time.Time, known map[int64]struct{}) (loadedQuotaWindows, error) {
	qRows, err := h.deps.UI.ListUIQuotaWindows(ctx, userID)
	if err != nil {
		return loadedQuotaWindows{}, err
	}

	out := loadedQuotaWindows{
		dedupByAcc: make(map[int64]map[string]quotaDedupEntry),
		dedupOrder: make(map[int64][]string),
		shareRead:  make(map[int64]bool),
		shareless:  make(map[int64]bool),
	}
	scopesSet := make(map[string]struct{})
	for _, q := range qRows {
		if hasShare, noShare := domain.QuotaWindowReportsShare(q.Source, q.Utilization != nil, q.ResetsAt != nil); hasShare || noShare {
			if hasShare {
				out.shareRead[q.ToolAccountID] = true
			}
			if noShare {
				out.shareless[q.ToolAccountID] = true
			}
		}
		// A window whose reset has elapsed carries no current signal; serving it would pin a stale
		// 100% alert on the UI (same rule as the domain's credit switch).
		if q.ResetsAt != nil && !q.ResetsAt.After(now) {
			continue
		}
		if normScope := strings.ToLower(strings.TrimSpace(q.Scope)); normScope != "" {
			scopesSet[normScope] = struct{}{}
		}
		if _, ok := known[q.ToolAccountID]; !ok {
			continue
		}
		dedupKey, candidate := quotaWindowCandidate(q, now)
		byKey := out.dedupByAcc[q.ToolAccountID]
		if byKey == nil {
			byKey = make(map[string]quotaDedupEntry)
			out.dedupByAcc[q.ToolAccountID] = byKey
		}
		if prev, exists := byKey[dedupKey]; !exists {
			byKey[dedupKey] = candidate
			out.dedupOrder[q.ToolAccountID] = append(out.dedupOrder[q.ToolAccountID], dedupKey)
		} else if betterQuotaWindow(candidate, prev) {
			byKey[dedupKey] = candidate
		}
	}
	_ = scopesSet
	return out, nil
}

func applyQuotaAccountWindowReadings(accounts []quotaAccount, shareRead, shareless map[int64]bool) {
	for i := range accounts {
		id := accounts[i].entry.ID
		hasShare := accounts[i].shareRead || shareRead[id]
		noShare := accounts[i].shareless || shareless[id]
		accounts[i].subscription.RemainderUnreadable = !domain.RemainderReadable(accounts[i].subscription, hasShare, noShare)
		accounts[i].pauseCaps = domain.PauseCapabilities(accounts[i].subscription)
	}
}

func sortQuotaWindows(wins []quotaWindowItem, accountType, provider string) {
	for i := range wins {
		pool := domain.WindowQuotaPool(accountType, provider, wins[i].Scope)
		wins[i].QuotaKey, wins[i].Sublimit = pool.QuotaKey, pool.Sublimit
	}
	keys := domain.AccountQuotaKeys(accountType, provider)
	sort.SliceStable(wins, func(i, j int) bool {
		return domain.QuotaKeyPosition(keys, wins[i].QuotaKey) < domain.QuotaKeyPosition(keys, wins[j].QuotaKey)
	})
}

func quotaAllowanceItems(resolved []domain.SubscriptionAllowance, capsRaw []byte, now time.Time) []quotaAllowanceItem {
	out := make([]quotaAllowanceItem, 0, len(resolved))
	for _, a := range resolved {
		backoff := domain.ActiveAccountBackoff(capsRaw, []string{a.QuotaKey}, now)
		item := quotaAllowanceItem{
			SubscriptionAllowance: a.ToAPIV3(),
			State:                 domain.AllowanceStateOf(a, backoff != nil),
			Level:                 domain.QuotaLevelOf(a.UsedShare),
		}
		if backoff != nil {
			retryAt := backoff.Until.UTC().Format(time.RFC3339Nano)
			item.RetryAt = &retryAt
			item.RetryAttempt = backoff.N
			item.RetryReason = httpx.NullableStrPtr(backoff.Reason)
		}
		out = append(out, item)
	}
	return out
}

func accountProperties(acc quotaAccount, windows []domain.QuotaWindow, items []quotaWindowItem, now time.Time) domain.SubscriptionProperties {
	subscription := acc.subscription
	subscription.ManualOnly, subscription.ZDR = acc.entry.ManualOnly, acc.entry.ZDR
	sourced := slices.Clone(windows)
	for i := range sourced {
		for _, item := range items {
			if item.Scope == sourced[i].Scope && item.Window == sourced[i].WindowName {
				sourced[i].Source = item.Source
			}
		}
	}
	return domain.PropertiesOf(subscription, sourced, now)
}

func accountMode(acc quotaAccount, windows []domain.QuotaWindow, now time.Time) apiv3.SubscriptionMode {
	account := acc.subscription
	account.Suspended, account.ManualOnly, account.AutoPick = acc.entry.Suspended, acc.entry.ManualOnly, acc.entry.AutoPick
	return domain.SubscriptionModeFacts{Account: account, Quotas: windows, Now: now}.Mode()
}

func accountAvailability(acc quotaAccount, wins []quotaWindowItem, windows []domain.QuotaWindow,
	slots []domain.InstallationAccount, active int, now time.Time,
) quotaAvailability {
	facts := domain.AccountAvailabilityInput{
		Suspended:   acc.entry.Suspended,
		KeyUnusable: domain.KeyUnusable(acc.subscription),
		Local:       acc.entry.Type == domain.ToolAccountType(domain.AccountTypeLocal) || acc.entry.BillingTier == domain.BillingTierLocal,
		LocalActive: active,
		Now:         now,
	}
	for _, s := range slots {
		if s.ToolAccountID == acc.entry.ID {
			facts.LocalSlots = append(facts.LocalSlots, s)
			facts.Connected = facts.Connected || acc.subscription.CredentialCustody == domain.CredentialCustodyOdeaManaged
		}
	}
	for _, machine := range acc.entry.Machines {
		service := accountServiceOn(machine, acc.toolChoices[machine.Machine])
		facts.Connected = facts.Connected || service == domain.MachineServes
		facts.AwaitsTool = facts.AwaitsTool || service == domain.MachineAwaitsTool
	}
	if pause := domain.ActiveAccountBackoff(acc.pauseCaps, domain.PauseKeys(acc.pauseCaps), now); pause != nil {
		facts.PausedUntil = &pause.Until
	}
	byWindow := make(map[string]domain.QuotaWindow, len(windows))
	for _, w := range windows {
		byWindow[w.Scope+"\x00"+w.WindowName] = w
	}
	for _, item := range wins {
		window := byWindow[item.Scope+"\x00"+item.Window]
		facts.Windows = append(facts.Windows, domain.AvailabilityWindow{
			Scope:      item.Scope,
			Share:      domain.QuotaShare(item.Window, item.Utilization),
			ResetsAt:   window.ResetsAt,
			MeasuredAt: window.MeasuredAt,
			Source:     item.Source,
		})
	}
	reason, until := domain.AccountAvailability(facts)
	var retryAt, resetsAt *time.Time
	switch reason {
	case domain.AvailabilityPaused:
		retryAt = until
	case domain.AvailabilityFull:
		resetsAt = until
	}
	return quotaAvailability{
		Available: reason.Available(),
		Excluded:  reason.Excluded(),
		Reason:    reason,
		RetryAt:   httpx.NullableTimeStr(retryAt),
		ResetsAt:  httpx.NullableTimeStr(resetsAt),
	}
}

func accountServiceOn(machine httpx.UiQuotaMachineItem, choices []domain.InventoryChoice) domain.MachineService {
	var code apiv3.QuotaReadCode
	if machine.ErrorCode != nil {
		code = *machine.ErrorCode
	}
	var tools []string
	if err := json.Unmarshal(machine.Tools, &tools); err != nil {
		tools = nil
	}
	return domain.AccountServiceOnMachine(string(machine.State), code, tools, domain.ToolDecisionsOf(choices))
}

func (h *Handler) assembleQuotaAccounts(now time.Time,
	accountsIn []quotaAccount,
	dedupByAcc map[int64]map[string]quotaDedupEntry, dedupOrder map[int64][]string,
	usageSummary httpx.OwnerAccountUsageSummary, slots []domain.InstallationAccount, active map[int64]int,
) []quotaAccountItem {
	installations := []domain.Installation{{Accounts: slots}}
	accounts := make([]quotaAccountItem, 0, len(accountsIn))
	providerKey := func(provider string) string { return strings.ToLower(strings.TrimSpace(provider)) }
	providerAccounts := make(map[string]int, len(accountsIn))
	for _, acc := range accountsIn {
		providerAccounts[providerKey(acc.provider)]++
	}
	for _, acc := range accountsIn {
		id := acc.entry.ID
		entry := acc.entry
		wins := make([]quotaWindowItem, 0, len(dedupOrder[id]))
		domainWins := make([]domain.QuotaWindow, 0, len(dedupOrder[id]))
		var latestMeasured *time.Time
		for _, k := range dedupOrder[id] {
			item := dedupByAcc[id][k]
			wins = append(wins, item.payload)
			var resetsAt *time.Time
			if item.payload.ResetsAt != nil {
				if parsed, err := time.Parse(time.RFC3339Nano, *item.payload.ResetsAt); err == nil {
					resetsAt = &parsed
				}
			}
			domainWins = append(domainWins, domain.QuotaWindow{
				ToolAccountID: id,
				Scope:         item.payload.Scope,
				WindowName:    item.payload.Window,
				Utilization:   item.payload.Utilization,
				ResetsAt:      resetsAt,
				Used:          item.payload.Used,
				Limit:         item.payload.Limit,
				MeasuredAt:    item.measuredAt,
			})
			if latestMeasured == nil || item.measuredAt.After(*latestMeasured) {
				t := item.measuredAt
				latestMeasured = &t
			}
		}
		sortQuotaWindows(wins, string(entry.Type), acc.provider)
		entry.Quotas = wins
		entry.Windows = wins
		resolved := domain.ResolveAccountAllowances(domain.ToolAccount{
			ID:                  id,
			Provider:            acc.provider,
			Type:                string(entry.Type),
			BillingTier:         entry.DetectedBillingTier,
			BillingTierOverride: acc.billingTierOverride,
			Allowances:          acc.allowances,
		}, domainWins, installations, now)
		entry.Allowances = quotaAllowanceItems(resolved, acc.pauseCaps, now)
		entry.QuotaReadable = httpx.BuildQuotaReadableJSON(acc.caps, latestMeasured, now)
		entry.ZDR = domain.ZDRMark(acc.marks.ZDR.Wire())
		entry.Supervised = acc.marks.Supervised
		entry.Properties = accountProperties(acc, domainWins, wins, now)
		fallbackProvider := ""
		if domain.TakesProviderUsageFallback(domain.ToolAccount{Type: string(entry.Type)}, providerAccounts[providerKey(acc.provider)]) {
			fallbackProvider = providerKey(acc.provider)
		}
		enrichQuotaAccountEntry(entry, id, fallbackProvider, acc.pauseCaps, usageSummary, now)
		entry.Availability = accountAvailability(acc, wins, domainWins, slots, active[id], now)
		entry.Mode = accountMode(acc, domainWins, now)
		accounts = append(accounts, *entry)
	}
	return accounts
}

func (h *Handler) ComputeQuotaAccounts(ctx context.Context, userID int64, now time.Time, includeUsage bool) ([]quotaAccountItem, []apiv3.UnreadPart, error) {
	if h.deps.UI == nil {
		return nil, nil, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeServiceUnavailable,
			"Subscriptions data is unavailable.",
			"Retry when the database is available.",
		)
	}
	accountsIn, err := h.loadQuotaAccounts(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	known := make(map[int64]struct{}, len(accountsIn))
	for _, acc := range accountsIn {
		known[acc.entry.ID] = struct{}{}
	}
	loadedWins, err := h.loadQuotaWindows(ctx, userID, now, known)
	if err != nil {
		return nil, nil, err
	}
	applyQuotaAccountWindowReadings(accountsIn, loadedWins.shareRead, loadedWins.shareless)
	machines, slots, err := h.deps.UI.ListUIQuotaMachines(ctx, userID, now)
	if err != nil {
		return nil, nil, err
	}
	var usageSummary httpx.OwnerAccountUsageSummary
	if includeUsage && h.deps.GetOwnerAccountUsageSummary != nil {
		usageSummary = h.deps.GetOwnerAccountUsageSummary(ctx, userID, now)
	}
	var active map[int64]int
	if h.deps.OpenSessionsByAccount != nil {
		active, err = h.deps.OpenSessionsByAccount(ctx, userID)
		if err != nil {
			return nil, nil, err
		}
	}
	var unread []apiv3.UnreadPart
	if includeUsage && usageSummary.Unreadable {
		unread = []apiv3.UnreadPart{apiv3.UnreadPartAccountUsage}
	}
	accounts := h.assembleQuotaAccounts(now, accountsIn, loadedWins.dedupByAcc, loadedWins.dedupOrder, usageSummary, slots, active)
	for i := range accounts {
		enrichQuotaAccess(&accounts[i], accountsIn[i], machines)
	}
	if includeUsage {
		unread = h.attachKeyConsumption(ctx, userID, now, accounts, subscriptionsOf(accountsIn), unread)
	}
	return accounts, unread, nil
}

func (h *Handler) handleUIQuotas(writer http.ResponseWriter, req *http.Request) {
	h.serveCoalesced(writer, req, "/api/v3/ui/quotas", func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		if !h.EnsureUIService(w, r) {
			return
		}
		now := h.deps.Clock.Now().UTC()
		accounts, unread, err := h.ComputeQuotaAccounts(r.Context(), actor.UserID, now, true)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, quotasResponse{
			Now:          now.Format(time.RFC3339Nano),
			ToolAccounts: accounts,
			Unread:       unread,
		})
	})
}

func (h *Handler) handleUIQuotasTokenHistory(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	if h.deps.GetPlanTokenTotals == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeServiceUnavailable,
			"Plan token totals are unavailable.",
			"Retry when the database is available.",
		))
		return
	}
	now := h.deps.Clock.Now().UTC()
	totals, start, err := h.deps.GetPlanTokenTotals(r.Context(), actor.UserID, now)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	tools := make([]planTokenTool, 0, len(totals))
	for _, total := range totals {
		points := make([]planTokenPoint, 0, len(total.Points))
		for _, point := range total.Points {
			points = append(points, planTokenPoint{Hour: point.Hour, Tokens: point.Tokens})
		}
		tools = append(tools, planTokenTool{Tool: total.Tool, Points: points})
	}
	httpx.WriteJSON(w, http.StatusOK, planTokenHistoryResponse{
		Now:     now.Format(time.RFC3339Nano),
		Start:   start.UTC().Format(time.RFC3339Nano),
		StepMin: 60,
		Tools:   tools,
	})
}

func (h *Handler) handleUIQuotasHistory(writer http.ResponseWriter, req *http.Request) {
	h.serveCoalesced(writer, req, "/api/v3/ui/quotas/history", func(w http.ResponseWriter, r *http.Request, actor domain.Actor) {
		if !h.EnsureUIService(w, r) {
			return
		}
		sinceMin := httpx.QueryInt(r, "since", 120)
		if sinceMin < 1 {
			sinceMin = 120
		}
		if sinceMin > 7*24*60 {
			sinceMin = 7 * 24 * 60
		}
		now := h.deps.Clock.Now().UTC()
		since := now.Add(-time.Duration(sinceMin) * time.Minute)
		rows, err := h.deps.UI.ListUIQuotaHistory(r.Context(), actor.UserID, since)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		points := make([]QuotaHistoryPoint, 0, len(rows))
		for _, row := range rows {
			points = append(points, QuotaHistoryPoint{
				AccountID:     row.ToolAccountID,
				ToolAccountID: row.ToolAccountID,
				Scope:         row.Scope,
				Window:        row.WindowName,
				Utilization:   row.Utilization,
				ResetsAt:      httpx.NullableTimeStr(row.ResetsAt),
				MeasuredAt:    row.MeasuredAt.UTC().Format(time.RFC3339Nano),
			})
		}

		httpx.WriteJSON(w, http.StatusOK, quotaHistoryResponse{
			Now:          now.Format(time.RFC3339Nano),
			SinceMin:     sinceMin,
			Measurements: points,
		})
	})
}
