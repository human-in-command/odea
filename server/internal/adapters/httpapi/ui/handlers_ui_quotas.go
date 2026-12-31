package ui

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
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
}

// newQuotaAccountEntry builds the response entry of one scanned account row.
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
	return &quotaAccountItem{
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
		Key:                   s.Key,
		Plan:                  planVal,
		ManualOnly:            s.ManualOnly,
		Suspended:             s.Suspended,
		AutoPick:              domain.EffectiveAutoPick(s.AutoPickState, effectiveTier),
		Machines:              httpx.ExtractAccountMachinesJSON(caps),
		Quotas:                make([]quotaWindowItem, 0),
		Windows:               make([]quotaWindowItem, 0),
		Allowances:            make([]quotaAllowanceItem, 0),
	}
}

// loadQuotaAccounts reads the owner's tool accounts, in provider/label/id order.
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
		})
		subscription.RemainderUnreadable = !domain.RemainderReadable(subscription, s.ShareRead, s.Shareless)
		entry := newQuotaAccountEntry(s, caps)
		entry.AccessMode, entry.CredentialCustody = subscription.AccessMode, subscription.CredentialCustody
		entry.CredentialState = subscription.CredentialState
		entry.CredentialFingerprint = httpx.NullableStrPtr(s.CredentialFingerprint)
		entry.CredentialUpdatedAt = httpx.NullableTimeStr(s.CredentialUpdatedAt)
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
		})
	}
	return accounts, nil
}

// quotaWindowCandidate builds the dedup candidate of one scanned quota row.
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

// betterQuotaWindow reports whether candidate replaces prev in the dedup.
func betterQuotaWindow(candidate, prev quotaDedupEntry) bool {
	return candidate.measuredAt.After(prev.measuredAt) ||
		(candidate.measuredAt.Equal(prev.measuredAt) && candidate.hasUtil && (!prev.hasUtil || candidate.util > prev.util))
}

// loadQuotaWindows reads the owner's quota rows and dedups them per
// (account, scope, window), keeping the best reading.
func (h *Handler) loadQuotaWindows(ctx context.Context, userID int64, now time.Time, known map[int64]struct{}) (map[int64]map[string]quotaDedupEntry, map[int64][]string, error) {
	qRows, err := h.deps.UI.ListUIQuotaWindows(ctx, userID)
	if err != nil {
		return nil, nil, err
	}

	dedupByAcc := make(map[int64]map[string]quotaDedupEntry)
	dedupOrder := make(map[int64][]string)
	scopesSet := make(map[string]struct{})
	for _, q := range qRows {
		// A window whose reset has already elapsed carries no current signal:
		// no post-reset measurement has replaced the row yet, so serving it
		// would pin a stale 100% alert on the UI (same rule as the domain's
		// credit switch, see domain/credit_switch.go singleAccountHasRoomForCause).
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
		byKey := dedupByAcc[q.ToolAccountID]
		if byKey == nil {
			byKey = make(map[string]quotaDedupEntry)
			dedupByAcc[q.ToolAccountID] = byKey
		}
		if prev, exists := byKey[dedupKey]; !exists {
			byKey[dedupKey] = candidate
			dedupOrder[q.ToolAccountID] = append(dedupOrder[q.ToolAccountID], dedupKey)
		} else if betterQuotaWindow(candidate, prev) {
			byKey[dedupKey] = candidate
		}
	}
	_ = scopesSet
	return dedupByAcc, dedupOrder, nil
}

// sortQuotaWindows orders the windows as the provider declares its quotas, and names
// the quota and sub-limit of each.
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

// quotaAllowanceItems adds to each quota its state and the pause that holds it.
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

func accountAvailability(acc quotaAccount, wins []quotaWindowItem, windows []domain.QuotaWindow,
	slots []domain.InstallationAccount, active int, now time.Time,
) quotaAvailability {
	facts := domain.AccountAvailabilityInput{
		Suspended:   acc.entry.Suspended,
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

// assembleQuotaAccounts fills windows, readability, marks and usage of each
// account entry, in the original account order.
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
		fallbackProvider := ""
		if domain.TakesProviderUsageFallback(domain.ToolAccount{Type: string(entry.Type)}, providerAccounts[providerKey(acc.provider)]) {
			fallbackProvider = providerKey(acc.provider)
		}
		enrichQuotaAccountEntry(entry, id, fallbackProvider, acc.pauseCaps, usageSummary, now)
		entry.Availability = accountAvailability(acc, wins, domainWins, slots, active[id], now)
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
	dedupByAcc, dedupOrder, err := h.loadQuotaWindows(ctx, userID, now, known)
	if err != nil {
		return nil, nil, err
	}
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
	accounts := h.assembleQuotaAccounts(now, accountsIn, dedupByAcc, dedupOrder, usageSummary, slots, active)
	for i := range accounts {
		enrichQuotaAccess(&accounts[i], accountsIn[i], machines)
	}
	return accounts, unread, nil
}

func (h *Handler) ComputeUsageSubscriptions(ctx context.Context, userID int64, now time.Time) (apiv3.UsageSubscriptionsResponse, error) {
	accounts, _, err := h.ComputeQuotaAccounts(ctx, userID, now, false)
	if err != nil {
		return apiv3.UsageSubscriptionsResponse{}, err
	}
	items := make([]apiv3.UsageSubscriptionItem, 0, len(accounts))
	for _, acc := range accounts {
		items = append(items, projectUsageSubscriptionItem(acc))
	}
	return apiv3.UsageSubscriptionsResponse{
		Now:           now.UTC().Format(time.RFC3339Nano),
		Subscriptions: items,
	}, nil
}

func projectUsageSubscriptionItem(acc quotaAccountItem) apiv3.UsageSubscriptionItem {
	nextAvailable := acc.Availability.RetryAt
	if nextAvailable == nil {
		nextAvailable = acc.Availability.ResetsAt
	}
	windows := make([]apiv3.UsageSubscriptionWindow, 0, len(acc.Windows))
	for _, w := range acc.Windows {
		shareUsed := domain.QuotaShare(w.Window, w.Utilization)
		var resetsAt *time.Time
		if w.ResetsAt != nil {
			if parsed, err := time.Parse(time.RFC3339Nano, *w.ResetsAt); err == nil {
				resetsAt = &parsed
			}
		}
		windows = append(windows, apiv3.UsageSubscriptionWindow{
			Scope:      w.Scope,
			Window:     w.Window,
			ShareUsed:  shareUsed,
			ShareLeft:  shareLeftFromUsed(shareUsed),
			ResetsAt:   w.ResetsAt,
			StartsAt:   httpx.NullableTimeStr(domain.QuotaWindowStart(w.Window, resetsAt)),
			MeasuredAt: w.MeasuredAt,
			Outdated:   w.Outdated,
		})
	}
	credits := make([]apiv3.UsageSubscriptionCredit, 0)
	for _, a := range acc.Allowances {
		if a.Kind != apiv3.AllowanceKindCredit || a.ExpiresAt == nil {
			continue
		}
		credits = append(credits, apiv3.UsageSubscriptionCredit{
			QuotaKey:   a.QuotaKey,
			ExpiresAt:  *a.ExpiresAt,
			ShareLeft:  shareLeftFromUsed(a.UsedShare),
			MeasuredAt: a.MeasuredAt,
		})
	}
	return apiv3.UsageSubscriptionItem{
		ID:          acc.ID,
		Name:        acc.Label,
		Provider:    acc.Provider,
		BillingTier: acc.BillingTier,
		Availability: apiv3.UsageSubscriptionAvailability{
			Available:       acc.Availability.Available,
			Excluded:        acc.Availability.Excluded,
			Reason:          acc.Availability.Reason,
			NextAvailableAt: nextAvailable,
		},
		Windows: windows,
		Credits: credits,
	}
}

func shareLeftFromUsed(used *float64) *float64 {
	if used == nil {
		return nil
	}
	left := math.Round((100.0-*used)*1e6) / 1e6
	if left < 0 {
		left = 0
	}
	if left > 100 {
		left = 100
	}
	return &left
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

// handleUIQuotasTokenHistory serves the ribbon's per-tool hourly token totals.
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
