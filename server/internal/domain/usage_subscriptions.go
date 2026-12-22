package domain

import (
	"sort"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// UsageAccountInput is one tool account as the subscriptions block reads it.
type UsageAccountInput struct {
	ID              int64
	Provider        string
	Label           string
	Tier            apiv3.BillingTier
	LastActivityAt  *time.Time
	ActiveSeconds7d int64
	Sessions24h     int
	Calls24h        *int64
	Sessions7d      int
	Calls7d         *int64
}

type quotaSeriesID struct {
	account       int64
	scope, window string
}

// BuildUsageSubscriptions builds the subscriptions block: one entry per paid
// quota window with its ForecastQuota / ForecastMonth verdict, and one row per
// free or local account, even without a call over the last 24 hours.
//
// Calls are known only when the account's sessions report them; an account
// without any session has a measured 0, one whose sessions report nothing has a
// null count and `not_reported`. The reserve of a paid window is the volume the
// account consumed over its cycle (volumes, keyed by PlanUsageQuotaCycles
// order); it is null when the window has no readable cycle or the read failed.
// The cache duration is null: no source measures it yet.
func BuildUsageSubscriptions(accounts []UsageAccountInput, history []QuotaHistorySample, volumes map[QuotaSeriesKey]UsageCycleVolume, since, until time.Time) apiv3.UsageSubscriptionsSummary {
	out := apiv3.UsageSubscriptionsSummary{
		Since: since.UTC().Format(time.RFC3339Nano),
		Until: until.UTC().Format(time.RFC3339Nano),
		Paid:  make([]apiv3.UsagePaidQuotaWindow, 0),
		Free:  make([]apiv3.UsageAccountActivity, 0),
		Local: make([]apiv3.UsageAccountActivity, 0),
	}
	byID := make(map[int64]UsageAccountInput, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}
	out.Paid = buildPaidQuotaWindows(byID, history, volumes, until)
	for _, a := range accounts {
		switch a.Tier {
		case apiv3.BillingTierFree:
			out.Free = append(out.Free, accountActivity(a))
		case apiv3.BillingTierLocal:
			out.Local = append(out.Local, accountActivity(a))
		}
	}
	return out
}

func accountActivity(a UsageAccountInput) apiv3.UsageAccountActivity {
	state := func(calls *int64, sessions int) apiv3.MeasureState {
		if calls != nil || sessions == 0 {
			return apiv3.MeasureMeasured
		}
		return apiv3.MeasureNotReported
	}
	row := apiv3.UsageAccountActivity{
		ToolAccountID: a.ID, AccountLabel: a.Label, Provider: a.Provider, BillingTier: a.Tier,
		Sessions24h: a.Sessions24h, Calls24h: a.Calls24h, CallsMeasure24h: state(a.Calls24h, a.Sessions24h),
		Sessions7d: a.Sessions7d, Calls7d: a.Calls7d, CallsMeasure7d: state(a.Calls7d, a.Sessions7d),
		ActiveSeconds7d: a.ActiveSeconds7d,
		Available:       true,
	}
	if row.Calls24h == nil && a.Sessions24h == 0 {
		zero := int64(0)
		row.Calls24h = &zero
	}
	if row.Calls7d == nil && a.Sessions7d == 0 {
		zero := int64(0)
		row.Calls7d = &zero
	}
	if a.LastActivityAt != nil {
		v := a.LastActivityAt.UTC().Format(time.RFC3339Nano)
		row.LastActivityAt = &v
	}
	return row
}

// QuotaSeriesKey names one paid quota window of an account.
type QuotaSeriesKey struct {
	AccountID     int64
	Scope, Window string
}

// Key returns the series a cycle belongs to.
func (c UsageQuotaCycle) Key() QuotaSeriesKey {
	return QuotaSeriesKey{AccountID: c.AccountID, Scope: c.Scope, Window: c.Window}
}

func groupPaidQuotaSeries(accounts map[int64]UsageAccountInput, history []QuotaHistorySample) (map[quotaSeriesID][]QuotaReading, []quotaSeriesID) {
	series := make(map[quotaSeriesID][]QuotaReading)
	for _, h := range history {
		acc, ok := accounts[h.ToolAccountID]
		if !ok || acc.Tier != apiv3.BillingTierPaid {
			continue
		}
		id := quotaSeriesID{h.ToolAccountID, strings.ToLower(strings.TrimSpace(h.Scope)), NormalizeQuotaWindow(h.Window)}
		series[id] = append(series[id], QuotaReading{At: h.MeasuredAt.UTC(), Utilization: h.Utilization, ResetsAt: h.ResetsAt})
	}
	ids := make([]quotaSeriesID, 0, len(series))
	for id := range series {
		ids = append(ids, id)
		r := series[id]
		sort.Slice(r, func(i, j int) bool { return r[i].At.Before(r[j].At) })
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := ids[i], ids[j]
		if a.account != b.account {
			return a.account < b.account
		}
		if a.scope != b.scope {
			return a.scope < b.scope
		}
		return a.window < b.window
	})
	return series, ids
}

func buildPaidQuotaWindows(accounts map[int64]UsageAccountInput, history []QuotaHistorySample, volumes map[QuotaSeriesKey]UsageCycleVolume, now time.Time) []apiv3.UsagePaidQuotaWindow {
	series, ids := groupPaidQuotaSeries(accounts, history)
	out := make([]apiv3.UsagePaidQuotaWindow, 0, len(ids))
	for _, id := range ids {
		w := paidQuotaWindow(accounts[id.account], id, series[id], now)
		if accountWideQuotaScope(id.scope) {
			if c, ok := quotaCycleOf(id, series[id], now); ok {
				if v, has := volumes[c.Key()]; has {
					w.Reserve = cycleReserve(c, v)
				}
			}
		}
		out = append(out, w)
	}
	return out
}

func paidQuotaWindow(acc UsageAccountInput, id quotaSeriesID, readings []QuotaReading, now time.Time) apiv3.UsagePaidQuotaWindow {
	last := readings[len(readings)-1]
	var forecast *QuotaForecast
	if QuotaMonthStart(id.window, readings) != nil {
		forecast = ForecastMonth(readings, now)
	} else {
		forecast = ForecastQuota(readings, now)
	}
	mc := len(readings)
	w := apiv3.UsagePaidQuotaWindow{
		ToolAccountID: id.account, AccountLabel: acc.Label, Provider: acc.Provider,
		Scope: id.scope, Window: id.window,
		Verdict:      apiv3.QuotaForecastVerdictUnknown,
		MeasureCount: &mc,
	}
	if now.Sub(last.At) <= QuotaStaleAfter {
		u := last.Utilization
		w.Utilization = &u
	}
	if last.ResetsAt != nil {
		v := last.ResetsAt.UTC().Format(time.RFC3339Nano)
		w.ResetsAt = &v
		if span := windowLength(id.window, last.ResetsAt); span > 0 {
			elapsed := 100 * (1 - float64(last.ResetsAt.Sub(now))/float64(span))
			if elapsed < 0 {
				elapsed = 0
			}
			if elapsed > 100 {
				elapsed = 100
			}
			w.ElapsedPct = &elapsed
		}
	}
	if forecast != nil {
		w.Verdict = apiv3.QuotaForecastVerdict(forecast.Verdict)
		w.FullAt = timeStr(forecast.FullAt)
		w.FullEarliest = timeStr(forecast.FullEarliest)
		w.FullLatest = timeStr(forecast.FullLatest)
		recent, usual := forecast.RecentPace, forecast.UsualPace
		w.RecentPace, w.UsualPace = &recent, &usual
	}
	return w
}

func timeStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := t.UTC().Format(time.RFC3339Nano)
	return &v
}
