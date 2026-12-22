package session

import (
	"strings"

	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

func attachComputedQuotaEstimates(
	view *usageComputedView,
	subData *sessionapp.UsageSubscriptionsData,
	filters domain.UsageQueryFilters,
) {
	if view.loadErr != nil {
		return
	}
	paidAccounts := collectPaidQuotaAccounts(subData, view.snap.Sessions)
	qh := view.snap.QuotaHistory
	hasSlice := view.screen.Rhythm.Slice != nil && filters.SliceFrom != nil && filters.SliceTo != nil
	if hasSlice {
		qh = sessionapp.FilterQuotaHistoryRange(qh, *filters.SliceFrom, *filters.SliceTo)
	}
	weightInputs := buildPaidQuotaWeightInputs(view, hasSlice)
	estimates, shares, margins := domain.BuildPaidQuotaEstimatesAndShares(paidAccounts, qh, weightInputs)
	view.quotaEstimates = estimates
	view.quotaShares = shares
	view.quotaMargins = margins
	for i := range view.screen.Sessions {
		item := &view.screen.Sessions[i].Item
		if sh, ok := shares[item.ID]; ok {
			v := sh
			item.QuotaSharePct = &v
		}
		if mg, ok := margins[item.ID]; ok {
			v := mg
			item.QuotaErrorMarginPct = &v
		}
	}
}

func collectPaidQuotaAccounts(
	subData *sessionapp.UsageSubscriptionsData,
	sessions []sessionports.UsageSessionRow,
) []domain.PaidQuotaAccountInput {
	seen := make(map[int64]domain.PaidQuotaAccountInput)
	if subData != nil {
		for _, a := range subData.Accounts {
			if a.Tier != apiv3.BillingTierPaid || a.ID <= 0 {
				continue
			}
			seen[a.ID] = domain.PaidQuotaAccountInput{
				AccountID: a.ID,
				Label:     a.Label,
				Provider:  a.Provider,
			}
		}
	}
	for _, r := range sessions {
		if r.ToolAccountID == nil || *r.ToolAccountID <= 0 || r.BillingTier != domain.BillingTierPaid {
			continue
		}
		if _, ok := seen[*r.ToolAccountID]; ok {
			continue
		}
		seen[*r.ToolAccountID] = domain.PaidQuotaAccountInput{
			AccountID: *r.ToolAccountID,
			Label:     r.AccountLabel,
			Provider:  domain.ResolveUsageSessionProvider(r.AccountProvider, r.AgentType, r.Adapter),
		}
	}
	out := make([]domain.PaidQuotaAccountInput, 0, len(seen))
	for _, a := range seen {
		out = append(out, a)
	}
	return out
}

func buildPaidQuotaWeightInputs(view *usageComputedView, hasSlice bool) []domain.SessionWeightInput {
	var startBar, endBar int
	if hasSlice && view.screen.Rhythm.Slice != nil {
		startBar = view.screen.Rhythm.Slice.StartBar
		endBar = view.screen.Rhythm.Slice.EndBar
	}
	out := make([]domain.SessionWeightInput, 0, len(view.snap.Sessions))
	for _, r := range view.snap.Sessions {
		if r.BillingTier != domain.BillingTierPaid {
			continue
		}
		modelStr := ""
		if r.Model != nil {
			modelStr = strings.TrimSpace(*r.Model)
		}
		lvl := resolveUsageSessionLevelOnly(r, view.snap, view.levelChoices, view.levelOverrides)
		mins := view.snap.CostMinutes[r.ID]
		inTok, outTok, crTok, cwTok, reqs := r.InTok, r.OutTok, r.CRTok, r.CWTok, r.Requests
		if hasSlice {
			mins = filterCostMinutesByBar(mins, startBar, endBar)
			if len(mins) == 0 {
				continue
			}
			inTok, outTok, crTok, cwTok, reqs = 0, 0, 0, 0, 0
		}
		out = append(out, domain.SessionWeightInput{
			SessionID:     r.ID,
			ToolAccountID: r.ToolAccountID,
			Tool:          resolvedUsageTool(r.AgentType, r.Adapter),
			Provider:      domain.ResolveUsageSessionProvider(r.AccountProvider, r.AgentType, r.Adapter),
			Model:         modelStr,
			Level:         lvl,
			Input:         inTok,
			Output:        outTok,
			CacheRead:     crTok,
			CacheWrite:    cwTok,
			Requests:      reqs,
			Minutes:       mins,
		})
	}
	return out
}

func filterCostMinutesByBar(minutes []domain.UsageCostMinute, startBar, endBar int) []domain.UsageCostMinute {
	if len(minutes) == 0 {
		return nil
	}
	out := make([]domain.UsageCostMinute, 0, len(minutes))
	for _, m := range minutes {
		if int(m.Bar) >= startBar && int(m.Bar) <= endBar {
			out = append(out, m)
		}
	}
	return out
}
