package domain

import (
	"strings"
	"time"
)

// A plan that reports the start of its running period says which refusals are
// over: those received before it. A refusal of the running period still holds.

func RefusalLiftedByReading(refusal QuotaWindow, reading []QuotaWindow, readAt time.Time) bool {
	if refusal.Source != QuotaSourceOutOfCredit || refusal.Utilization == nil {
		return false
	}
	if !readAt.After(refusal.MeasuredAt) {
		return false
	}
	wantScope := strings.ToLower(strings.TrimSpace(refusal.Scope))
	hasMeasured := false
	for _, item := range reading {
		if strings.ToLower(strings.TrimSpace(item.Scope)) != wantScope {
			continue
		}
		if item.Utilization == nil {
			continue
		}
		hasMeasured = true
		if *item.Utilization >= WallThreshold {
			return false
		}
	}
	return hasMeasured
}

// PeriodStart returns the latest of the period starts a reading reports that
// has begun by now, nil when none has: a period still to come is not the
// running one.
func PeriodStart(starts []*time.Time, now time.Time) *time.Time {
	var latest *time.Time
	for _, s := range starts {
		if s != nil && !s.After(now) && (latest == nil || s.After(*latest)) {
			latest = s
		}
	}
	return latest
}

// RefusalPredatesPeriod reports whether w is the window of a refusal received
// before the running period started.
func RefusalPredatesPeriod(w QuotaWindow, start time.Time) bool {
	return w.Source == QuotaSourceOutOfCredit && w.Utilization != nil && w.MeasuredAt.Before(start)
}

// RefusalHoldsInPeriod reports whether w is the window of a refusal received in
// the running period and still in force: a reading that gives no share used
// must not erase it.
func RefusalHoldsInPeriod(w QuotaWindow, start, now time.Time) bool {
	return w.Source == QuotaSourceOutOfCredit && !w.MeasuredAt.Before(start) && WindowEnabled(w, now)
}

// PausePredatesPeriod reports whether an account pause comes from a quota
// refusal received before the running period started. A pause that does not
// say when it was received is left to run.
func PausePredatesPeriod(st *AccountBackoff, start time.Time) bool {
	return st != nil && !st.At.IsZero() && st.At.Before(start) && isQuotaPause(st.Reason)
}
