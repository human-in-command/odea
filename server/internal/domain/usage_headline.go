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
// counts are null when the handoffs block is unknown. Calls by tier are
// known only when every session of that tier reports them: otherwise null.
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
	type tierCalls struct {
		sum     int64
		known   bool
		unknown bool
	}
	byTier := map[apiv3.BillingTier]*tierCalls{}
	for _, s := range sessions {
		if s.BillingTier == nil {
			continue
		}
		t := byTier[*s.BillingTier]
		if t == nil {
			t = &tierCalls{}
			byTier[*s.BillingTier] = t
		}
		if s.Measures.Calls == nil {
			t.unknown = true
			continue
		}
		t.sum += *s.Measures.Calls
		t.known = true
	}
	calls := func(tier apiv3.BillingTier) *int64 {
		t := byTier[tier]
		if t == nil {
			zero := int64(0)
			return &zero
		}
		if !t.known || t.unknown {
			return nil
		}
		v := t.sum
		return &v
	}
	h.PaidCalls, h.FreeCalls, h.LocalCalls = calls(apiv3.BillingTierPaid), calls(apiv3.BillingTierFree), calls(apiv3.BillingTierLocal)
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
