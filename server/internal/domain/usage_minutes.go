package domain

import (
	"sort"
	"time"

	"odea/shared/apiv3"
)

// UsageMinuteInput is one recorded activity minute of a session.
type UsageMinuteInput struct {
	Minute             time.Time
	WorkingSeconds     int
	Reasoning          *string
	Input              int64
	Output             int64
	CacheRead          int64
	CacheWrite         int64
	CacheWriteReported bool
	Requests           int64
	RequestsReported   bool
}

// UsageHandoffEventInput is a handoff or sleep event of a session at a time.
type UsageHandoffEventInput struct {
	Kind            apiv3.UsageMinuteEventKind
	At              time.Time
	HandoffID       int64
	TargetSessionID *int64
}

// BuildUsageSessionMinutes builds the minute-by-minute detail of one session
// over [from, to): its activity minutes with the five measures, the cache hit
// rate and the pause since the previous recorded minute, plus the events that
// happened on each minute (cold reloads and cache losses from the same cache
// analysis as the efficiency summary; handoffs, sleep and wake as recorded).
// Idle minutes with no event are not listed. The totals sum the listed minutes.
func BuildUsageSessionMinutes(
	startedAt, from, to time.Time,
	minutes []UsageMinuteInput,
	events []UsageHandoffEventInput,
) ([]apiv3.UsageSessionMinuteItem, apiv3.UsageMeasureTotals) {
	cache := make([]UsageCacheMinute, 0, len(minutes))
	for _, m := range minutes {
		cache = append(cache, UsageCacheMinute{Minute: m.Minute, Input: m.Input, CacheRead: m.CacheRead, CacheWrite: m.CacheWrite})
	}
	byMinute := map[time.Time]*apiv3.UsageSessionMinuteItem{}
	var order []time.Time
	item := func(t time.Time) *apiv3.UsageSessionMinuteItem {
		t = t.UTC().Truncate(time.Minute)
		if it, ok := byMinute[t]; ok {
			return it
		}
		it := &apiv3.UsageSessionMinuteItem{
			Minute: t.Format(time.RFC3339Nano), Events: []apiv3.UsageSessionMinuteEvent{},
		}
		byMinute[t] = it
		order = append(order, t)
		return it
	}

	sorted := append([]UsageMinuteInput(nil), minutes...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Minute.Before(sorted[j].Minute) })
	var prev *time.Time
	measures := make([]apiv3.UsageMeasureTotals, 0, len(sorted))
	for _, m := range sorted {
		if m.Minute.Before(from) || !m.Minute.Before(to) {
			continue
		}
		it := item(m.Minute)
		it.WorkingSeconds, it.Reasoning = m.WorkingSeconds, m.Reasoning
		it.Measures = NewUsageMeasureTotals(m.Input, m.Output, m.CacheRead, m.CacheWrite, m.CacheWriteReported, m.Requests, m.RequestsReported)
		it.HitRatePct = hitRatePct(m.CacheRead, m.Input+m.CacheWrite+m.CacheRead)
		if prev != nil {
			if gap := int64(m.Minute.Sub(*prev).Seconds()) - 60; gap > 0 {
				it.PauseSeconds = &gap
			}
		}
		t := m.Minute
		prev = &t
		measures = append(measures, it.Measures)
	}
	if eff := ComputeSessionCacheEfficiency(startedAt, from, to, cache); eff != nil {
		for _, mark := range eff.Marks {
			it := item(mark.Minute)
			it.Events = append(it.Events, apiv3.UsageSessionMinuteEvent{EventKind: mark.Kind})
		}
	}
	for _, e := range events {
		if e.At.Before(from) || !e.At.Before(to) {
			continue
		}
		hid := e.HandoffID
		it := item(e.At)
		it.Events = append(it.Events, apiv3.UsageSessionMinuteEvent{EventKind: e.Kind, HandoffID: &hid, TargetSessionID: e.TargetSessionID})
	}
	sort.Slice(order, func(i, j int) bool { return order[i].Before(order[j]) })
	out := make([]apiv3.UsageSessionMinuteItem, 0, len(order))
	for _, t := range order {
		out = append(out, *byMinute[t])
	}
	return out, SumUsageMeasures(measures)
}
