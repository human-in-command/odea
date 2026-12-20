package domain

import (
	"time"

	"odea/shared/apiv3"
)

// UsageQuotaCycle is the period of a paid quota window whose consumed volume
// the screen shows: the running cycle, or the previous completed one right after
// a reset (until a reading of the new cycle arrives).
type UsageQuotaCycle struct {
	AccountID   int64
	Scope       string
	Window      string
	From, To    time.Time
	Previous    bool
	ConsumedPct *float64
}

// UsageCycleVolume is what an account consumed over one cycle. Requests is only
// meaningful when RequestsReported; Sessions counts the sessions that left
// activity in the cycle.
type UsageCycleVolume struct {
	Tokens           int64
	Requests         int64
	RequestsReported bool
	Sessions         int64
}

// accountWideQuotaScope tells whether a quota window covers the whole account
// (no scope, or the general one) rather than one model family.
func accountWideQuotaScope(scope string) bool { return scope == "" || scope == "general" }

// PlanUsageQuotaCycles lists the cycle of every paid quota window whose volume
// can be read. A window scoped to one model family is skipped: the volume of an
// account cannot be bounded to it, so its reserve stays unknown.
func PlanUsageQuotaCycles(accounts []UsageAccountInput, history []QuotaHistorySample, now time.Time) []UsageQuotaCycle {
	byID := make(map[int64]UsageAccountInput, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}
	series, ids := groupPaidQuotaSeries(byID, history)
	out := make([]UsageQuotaCycle, 0, len(ids))
	for _, id := range ids {
		if !accountWideQuotaScope(id.scope) {
			continue
		}
		if c, ok := quotaCycleOf(id, series[id], now); ok {
			out = append(out, c)
		}
	}
	return out
}

// quotaCycleOf places the running cycle of a window, or the previous one when
// the last reading awaits a reset that already happened. The start is the last
// reset seen in the readings, else one window length before the next reset.
func quotaCycleOf(id quotaSeriesID, readings []QuotaReading, now time.Time) (UsageQuotaCycle, bool) {
	if len(readings) == 0 {
		return UsageQuotaCycle{}, false
	}
	last := readings[len(readings)-1]
	if last.ResetsAt == nil {
		return UsageQuotaCycle{}, false
	}
	end := *last.ResetsAt
	length := windowLength(id.window, last.ResetsAt)
	if length <= 0 {
		return UsageQuotaCycle{}, false
	}
	start := end.Add(-length)
	for i := len(readings) - 2; i >= 0; i-- {
		if r := readings[i].ResetsAt; r != nil && r.Before(end.Add(-time.Hour)) && !r.After(last.At) {
			if r.After(start) {
				start = *r
			}
			break
		}
	}
	c := UsageQuotaCycle{AccountID: id.account, Scope: id.scope, Window: id.window, From: start.UTC()}
	if now.Before(end) {
		c.To = now.UTC()
		if now.Sub(last.At) <= QuotaStaleAfter {
			u := last.Utilization
			c.ConsumedPct = &u
		}
	} else {
		c.To, c.Previous = end.UTC(), true
		u := last.Utilization
		c.ConsumedPct = &u
	}
	if !c.To.After(c.From) {
		return UsageQuotaCycle{}, false
	}
	return c, true
}

// CycleMinuteSignal describes one session-minute's request-reporting state
// inside a quota cycle.
type CycleMinuteSignal struct {
	HasSessionMetrics       bool
	MetricsRequestsReported bool
	MinuteRequestsReported  bool
}

// CycleRequestsReported decides whether a quota cycle's request sum is
// reported, matching the session_metrics-first rule of ListUsageSessions:
// when a session has token metrics, tokens_request_count decides; otherwise
// the activity_minutes request column decides.
func CycleRequestsReported(signals []CycleMinuteSignal) bool {
	for _, s := range signals {
		if s.HasSessionMetrics {
			if s.MetricsRequestsReported {
				return true
			}
			continue
		}
		if s.MinuteRequestsReported {
			return true
		}
	}
	return false
}

func cycleReserve(c UsageQuotaCycle, v UsageCycleVolume) *apiv3.UsagePaidQuotaReserve {
	tokens := v.Tokens
	r := &apiv3.UsagePaidQuotaReserve{Tokens: &tokens, PreviousCycle: c.Previous, ConsumedPct: c.ConsumedPct, CallsMeasure: apiv3.MeasureMeasured}
	switch {
	case v.RequestsReported:
		calls := v.Requests
		r.Calls = &calls
	case v.Sessions == 0:
		zero := int64(0)
		r.Calls = &zero
	default:
		r.CallsMeasure = apiv3.MeasureNotReported
	}
	return r
}
