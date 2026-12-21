package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	uiports "odea/server/internal/ports/ui"
)

// quotaDedupEntry is the best deduplicated reading of one (account, scope, window).
type quotaDedupEntry struct {
	measuredAt time.Time
	util       float64
	hasUtil    bool
	payload    uiQuotaWindowItem
}

// quotaCaps is the subset of an account's raw capabilities JSONB the quotas
// view reads by name (provider label, plan), plus the raw document for the
// connector-declared machines object, whose shape the server never defines.
type quotaCaps struct {
	ProviderLabel    string         `json:"provider_label"`
	ProviderLabelAlt string         `json:"provider_libelle"`
	Plan             string         `json:"plan"`
	Raw              map[string]any `json:"-"`
}

// quotaAccount bundles one scanned account row with everything derived from
// it, so the loaders pass one value per account instead of parallel maps.
type quotaAccount struct {
	entry    *uiQuotaAccountItem
	caps     quotaCaps
	capsRaw  []byte
	provider string
}

// quotaAccountCaps parses the raw capabilities JSONB of an account row.
func quotaAccountCaps(capsRaw []byte) quotaCaps {
	var caps quotaCaps
	if len(capsRaw) > 0 {
		_ = json.Unmarshal(capsRaw, &caps)
		_ = json.Unmarshal(capsRaw, &caps.Raw)
	}
	return caps
}

// newQuotaAccountEntry builds the response entry of one scanned account row.
func newQuotaAccountEntry(s uiports.UIQuotaAccountRow, caps quotaCaps) *uiQuotaAccountItem {
	provLabel := httpx.ProviderDisplayLabel(s.Provider)
	if pl := caps.ProviderLabel; strings.TrimSpace(pl) != "" {
		provLabel = pl
	} else if pl := caps.ProviderLabelAlt; strings.TrimSpace(pl) != "" {
		provLabel = pl
	}
	var planVal *string
	if p := caps.Plan; strings.TrimSpace(p) != "" {
		planVal = &p
	}
	detectedTier := domain.NormalizeBillingTier(s.BillingTier, string(s.Type))
	effectiveTier := domain.EffectiveBillingTier(detectedTier, s.BillingTierOverride)
	return &uiQuotaAccountItem{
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
		Key:                   s.Key,
		Plan:                  planVal,
		ManualOnly:            s.ManualOnly,
		Suspended:             s.Suspended,
		AutoPick:              domain.EffectiveAutoPick(s.AutoPickState, effectiveTier),
		Machines:              httpx.ExtractAccountMachinesJSON(caps.Raw),
		Quotas:                make([]uiQuotaWindowItem, 0),
		Windows:               make([]uiQuotaWindowItem, 0),
	}
}

// loadQuotaAccounts reads the owner's tool accounts, in provider/label/id order.
func (rt *Router) loadQuotaAccounts(ctx context.Context, userID int64) ([]quotaAccount, error) {
	rows, err := rt.deps.UI.ListUIQuotaAccounts(ctx, userID)
	if err != nil {
		return nil, err
	}
	accounts := make([]quotaAccount, 0, len(rows))
	for _, s := range rows {
		if domain.IsHiddenDefaultAccount(s.Provider, s.Key, string(s.Type)) {
			continue
		}
		caps := quotaAccountCaps(s.CapabilitiesRaw)
		accounts = append(accounts, quotaAccount{
			entry:    newQuotaAccountEntry(s, caps),
			caps:     caps,
			capsRaw:  s.CapabilitiesRaw,
			provider: s.Provider,
		})
	}
	return accounts, nil
}

// quotaWindowCandidate builds the dedup candidate of one scanned quota row.
func quotaWindowCandidate(scope, windowName, source, rel string, util *float64, resetsAt *time.Time, measuredAt time.Time, machine *string) (string, quotaDedupEntry) {
	normScope := strings.ToLower(strings.TrimSpace(scope))
	normWin := httpx.NormalizeQuotaWindow(windowName)
	normRel := httpx.NormalizeReliability(rel)
	var uVal float64
	hasUtil := util != nil
	if hasUtil {
		uVal = *util
	}
	return normScope + "\x00" + normWin, quotaDedupEntry{
		measuredAt: measuredAt.UTC(),
		util:       uVal,
		hasUtil:    hasUtil,
		payload: uiQuotaWindowItem{
			Scope:       normScope,
			Window:      normWin,
			Utilization: util,
			Unit:        domain.QuotaUnit(httpx.QuotaUnit(normWin)),
			Official:    normRel == "official",
			ResetsAt:    httpx.NullableTimeStr(resetsAt),
			MeasuredAt:  measuredAt.UTC().Format(time.RFC3339Nano),
			Source:      source,
			Reliability: domain.QuotaReliability(normRel),
			Machine:     httpx.DerefStrPtr(machine),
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
func (rt *Router) loadQuotaWindows(ctx context.Context, userID int64, now time.Time, known map[int64]struct{}) (map[int64]map[string]quotaDedupEntry, map[int64][]string, error) {
	qRows, err := rt.deps.UI.ListUIQuotaWindows(ctx, userID)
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
		dedupKey, candidate := quotaWindowCandidate(q.Scope, q.WindowName, q.Source, q.Reliability, q.Utilization, q.ResetsAt, q.MeasuredAt, q.Machine)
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

// assembleQuotaAccounts fills windows, readability, marks and usage of each
// account entry, in the original account order.
func (rt *Router) assembleQuotaAccounts(ctx context.Context, userID int64, now time.Time,
	accountsIn []quotaAccount,
	dedupByAcc map[int64]map[string]quotaDedupEntry, dedupOrder map[int64][]string,
	usageSummary sessionports.OwnerAccountUsageSummary,
) []uiQuotaAccountItem {
	accountMarksMap, _ := rt.loadAccountMarks(ctx, userID, false)
	accounts := make([]uiQuotaAccountItem, 0, len(accountsIn))
	for _, acc := range accountsIn {
		id := acc.entry.ID
		entry := acc.entry
		wins := make([]uiQuotaWindowItem, 0, len(dedupOrder[id]))
		var latestMeasured *time.Time
		for _, k := range dedupOrder[id] {
			item := dedupByAcc[id][k]
			wins = append(wins, item.payload)
			if latestMeasured == nil || item.measuredAt.After(*latestMeasured) {
				t := item.measuredAt
				latestMeasured = &t
			}
		}
		entry.Quotas = wins
		entry.Windows = wins
		entry.QuotaReadable = httpx.BuildQuotaReadableJSON(httpx.AnyToRawMap(acc.caps.Raw), latestMeasured, now)
		marks := accountMarksMap[id]
		entry.ZDR = domain.ZDRMark(marks.ZDR.Wire())
		entry.Supervised = marks.Supervised
		enrichQuotaAccountEntry(entry, id, acc.provider, acc.capsRaw, usageSummary, now)
		accounts = append(accounts, *entry)
	}
	return accounts
}

func (rt *Router) handleUIQuotas(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	now := rt.deps.Clock.Now().UTC()

	accountsIn, err := rt.loadQuotaAccounts(r.Context(), actor.UserID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	known := make(map[int64]struct{}, len(accountsIn))
	for _, acc := range accountsIn {
		known[acc.entry.ID] = struct{}{}
	}
	dedupByAcc, dedupOrder, err := rt.loadQuotaWindows(r.Context(), actor.UserID, now, known)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var usageSummary sessionports.OwnerAccountUsageSummary
	if rt.deps.Sessions != nil {
		usageSummary = rt.deps.Sessions.GetOwnerAccountUsageSummary(r.Context(), actor.UserID, now)
	}
	accounts := rt.assembleQuotaAccounts(r.Context(), actor.UserID, now, accountsIn, dedupByAcc, dedupOrder, usageSummary)
	httpx.WriteJSON(w, http.StatusOK, uiQuotasResponse{
		Now:          now.Format(time.RFC3339Nano),
		ToolAccounts: accounts,
	})
}

func (rt *Router) handleUIQuotasHistory(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	sinceMin := httpx.QueryInt(r, "since", 120)
	if sinceMin < 1 {
		sinceMin = 120
	}
	if sinceMin > 7*24*60 {
		sinceMin = 7 * 24 * 60
	}
	now := rt.deps.Clock.Now().UTC()
	since := now.Add(-time.Duration(sinceMin) * time.Minute)
	rows, err := rt.deps.UI.ListUIQuotaHistory(r.Context(), actor.UserID, since)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	points := make([]uiQuotaHistoryPoint, 0, len(rows))
	for _, row := range rows {
		points = append(points, uiQuotaHistoryPoint{
			AccountID:     row.ToolAccountID,
			ToolAccountID: row.ToolAccountID,
			Scope:         row.Scope,
			Window:        httpx.NormalizeQuotaWindow(row.WindowName),
			Utilization:   row.Utilization,
			ResetsAt:      httpx.NullableTimeStr(row.ResetsAt),
			MeasuredAt:    row.MeasuredAt.UTC().Format(time.RFC3339Nano),
		})
	}

	httpx.WriteJSON(w, http.StatusOK, uiQuotaHistoryResponse{
		Now:          now.Format(time.RFC3339Nano),
		SinceMin:     sinceMin,
		Measurements: points,
	})
}
