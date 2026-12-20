package domain

import (
	"time"

	"odea/shared/apiv3"
)

// headlineRank orders forecast verdicts from the most to the least pressing.
func headlineRank(v apiv3.QuotaForecastVerdict) int {
	switch v {
	case apiv3.QuotaForecastVerdictFull:
		return 0
	case apiv3.QuotaForecastVerdictRunsOut:
		return 1
	case apiv3.QuotaForecastVerdictLikelyRunsOut:
		return 2
	case apiv3.QuotaForecastVerdictLikelyHolds:
		return 3
	case apiv3.QuotaForecastVerdictHolds:
		return 4
	}
	return 5
}

// headlineCase maps a forecast verdict to the closed headline list: the verdict
// is the forecast's own, never recomputed.
func headlineCase(v apiv3.QuotaForecastVerdict) apiv3.UsageHeadlineCase {
	switch v {
	case apiv3.QuotaForecastVerdictFull:
		return apiv3.UsageHeadlineExhausted
	case apiv3.QuotaForecastVerdictRunsOut, apiv3.QuotaForecastVerdictLikelyRunsOut:
		return apiv3.UsageHeadlineRunsOut
	case apiv3.QuotaForecastVerdictHolds, apiv3.QuotaForecastVerdictLikelyHolds:
		return apiv3.UsageHeadlineHolds
	}
	return apiv3.UsageHeadlineInsufficient
}

// BuildUsageHeadline builds the overview headline from the paid windows'
// ForecastQuota / ForecastMonth verdicts (the most pressing one decides), and
// from the span's sessions, measures and handoffs. Without a paid window, or
// with only unknown verdicts, the case is `insufficient`. Handoff and wake
// counts are null when the handoffs block is unknown. Calls by tier use the
// same partial-sum rule as SumUsageMeasures (a tier with no sessions has 0
// calls; a tier mixing reported and unreported sessions keeps its known sum
// with *_calls_partial set to true; a tier with only unreported sessions stays
// null). Shares are null whenever any tier is unknown or partial.
func BuildUsageHeadline(
	sessions []apiv3.UsageSessionItem,
	total apiv3.UsageMeasureTotals,
	subs *apiv3.UsageSubscriptionsSummary,
	handoffs *apiv3.UsageHandoffsSummary,
	since, until time.Time,
) apiv3.UsageHeadline {
	h := apiv3.UsageHeadline{
		Case:     apiv3.UsageHeadlineInsufficient,
		Since:    since.UTC().Format(time.RFC3339Nano),
		Until:    until.UTC().Format(time.RFC3339Nano),
		Sessions: len(sessions),
		Measures: total,
	}
	if subs != nil {
		applyHeadlineForecast(&h, subs.Paid)
	}
	applyHeadlineCalls(&h, sessions)
	if handoffs != nil {
		succeeded, total, wakes := handoffs.Succeeded, handoffs.Succeeded+handoffs.Failed, handoffs.Sleep.Woken
		h.HandoffsSucceeded, h.HandoffsTotal, h.WakesCount = &succeeded, &total, &wakes
	}
	return h
}

func applyHeadlineForecast(h *apiv3.UsageHeadline, paid []apiv3.UsagePaidQuotaWindow) {
	var primary *apiv3.UsagePaidQuotaWindow
	for i := range paid {
		w := &paid[i]
		if headlineCase(w.Verdict) == apiv3.UsageHeadlineInsufficient {
			continue
		}
		if primary == nil || headlineRank(w.Verdict) < headlineRank(primary.Verdict) {
			primary = w
		}
		if headlineRank(w.Verdict) <= headlineRank(apiv3.QuotaForecastVerdictLikelyRunsOut) {
			h.AffectedCount++
		}
	}
	if primary == nil {
		return
	}
	h.Case = headlineCase(primary.Verdict)
	id, label, scope, window := primary.ToolAccountID, primary.AccountLabel, primary.Scope, primary.Window
	h.PrimaryAccountID, h.PrimaryAccountLabel, h.PrimaryScope, h.PrimaryWindow = &id, &label, &scope, &window
	h.ResetsAt, h.FullAt = primary.ResetsAt, primary.FullAt
}

func applyHeadlineCalls(h *apiv3.UsageHeadline, sessions []apiv3.UsageSessionItem) {
	byTier := map[apiv3.BillingTier][]apiv3.UsageMeasureTotals{}
	for _, s := range sessions {
		if s.BillingTier == nil {
			continue
		}
		byTier[*s.BillingTier] = append(byTier[*s.BillingTier], s.Measures)
	}
	tierCalls := func(tier apiv3.BillingTier) (*int64, bool) {
		items := byTier[tier]
		if len(items) == 0 {
			zero := int64(0)
			return &zero, false
		}
		res := SumUsageMeasures(items)
		return res.Calls, res.CallsPartial
	}
	h.PaidCalls, h.PaidCallsPartial = tierCalls(apiv3.BillingTierPaid)
	h.FreeCalls, h.FreeCallsPartial = tierCalls(apiv3.BillingTierFree)
	h.LocalCalls, h.LocalCallsPartial = tierCalls(apiv3.BillingTierLocal)
	if h.PaidCallsPartial || h.FreeCallsPartial || h.LocalCallsPartial {
		return // a share of a partial total is unknown
	}
	var all int64
	for _, c := range []*int64{h.PaidCalls, h.FreeCalls, h.LocalCalls} {
		if c == nil {
			return // a share of an unknown total is unknown
		}
		all += *c
	}
	if all == 0 {
		return
	}
	pct := func(c *int64) *float64 { v := 100 * float64(*c) / float64(all); return &v }
	h.PaidSharePct, h.FreeSharePct, h.LocalSharePct = pct(h.PaidCalls), pct(h.FreeCalls), pct(h.LocalCalls)
}
