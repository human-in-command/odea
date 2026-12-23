package domain

import (
	"sort"
	"time"

	"odea/shared/apiv3"
)

// UsageHandoffInput is one handoff reduced to what the usage screen counts.
type UsageHandoffInput struct {
	Trigger     HandoffTrigger
	State       HandoffState
	EndMode     string
	RequestedAt time.Time
	DoneAt      *time.Time
	// DepositedAt is set once a sleep's note was deposited: the session slept.
	DepositedAt *time.Time
	// WakeAttempted is set once a launch action carried the wake: a wake was
	// really tried, whatever its outcome.
	WakeAttempted bool
}

// BuildUsageHandoffs counts handoffs over [since, until) by cause, with sleep
// and wake counted separately.
//
// Causes: an automatic handoff is a context handoff, a manual one is manual. A
// quota cause is not recorded anywhere, so it never gets a row: absent means
// not measured, never 0. A handoff succeeded when done, failed when abandoned;
// open ones are not counted yet. Its duration is request to done. Warm
// hibernations (trigger hibernate) are not handoffs: hibernated counts every
// one requested in the span, woken the ones that completed, wake_failed the
// wakes that were tried and abandoned, closed the ones ended in closed mode or
// ended while asleep. A sleep abandoned before its note was deposited never
// slept and no wake was tried: it counts as hibernated only.
func BuildUsageHandoffs(rows []UsageHandoffInput, since, until time.Time) apiv3.UsageHandoffsSummary {
	type acc struct {
		succeeded, failed int
		durations         []int64
	}
	byCause := map[apiv3.UsageHandoffCause]*acc{}
	total := &acc{}
	var sleep apiv3.UsageSleepSummary
	for _, r := range rows {
		if r.RequestedAt.Before(since) || !r.RequestedAt.Before(until) {
			continue
		}
		if r.Trigger == HandoffTriggerHibernate {
			countSleep(&sleep, r)
			continue
		}
		cause := apiv3.UsageHandoffCauseManual
		if r.Trigger == HandoffTriggerAuto {
			cause = apiv3.UsageHandoffCauseContext
		}
		a := byCause[cause]
		if a == nil {
			a = &acc{}
			byCause[cause] = a
		}
		for _, t := range []*acc{a, total} {
			switch r.State {
			case HandoffStateDone:
				t.succeeded++
				if r.DoneAt != nil && !r.DoneAt.Before(r.RequestedAt) {
					t.durations = append(t.durations, int64(r.DoneAt.Sub(r.RequestedAt).Seconds()))
				}
			case HandoffStateAbandoned:
				t.failed++
			}
		}
	}
	out := apiv3.UsageHandoffsSummary{
		Since:           since.UTC().Format(time.RFC3339Nano),
		Until:           until.UTC().Format(time.RFC3339Nano),
		Succeeded:       total.succeeded,
		Failed:          total.failed,
		MedianDurationS: medianDurationS(total.durations),
		ByCause:         make([]apiv3.UsageHandoffCauseStats, 0, len(byCause)),
		Sleep:           sleep,
	}
	for _, cause := range apiv3.AllUsageHandoffCauses() {
		if a := byCause[cause]; a != nil {
			out.ByCause = append(out.ByCause, apiv3.UsageHandoffCauseStats{
				Cause: cause, Succeeded: a.succeeded, Failed: a.failed,
				MedianDurationS: medianDurationS(a.durations),
			})
		}
	}
	return out
}

// countSleep classifies one sleep by what happened to it, on fields only. A
// sleep ended without a wake (the session was terminated while asleep) is not
// a failed wake: it is closed.
func countSleep(s *apiv3.UsageSleepSummary, r UsageHandoffInput) {
	s.Hibernated++
	closed := r.EndMode == "closed"
	switch r.State {
	case HandoffStateDone:
		s.Woken++
	case HandoffStateAbandoned:
		if r.WakeAttempted {
			s.WakeFailed++
		} else if r.DepositedAt != nil {
			closed = true
		}
	}
	if closed {
		s.Closed++
	}
}

func medianDurationS(vals []int64) *int64 {
	if len(vals) == 0 {
		return nil
	}
	sorted := append([]int64(nil), vals...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	n := len(sorted)
	m := sorted[n/2]
	if n%2 == 0 {
		m = (sorted[n/2-1] + sorted[n/2]) / 2
	}
	return &m
}
