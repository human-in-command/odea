package httpx

import (
	"log/slog"
	"time"
)

// Per-route thresholds for logRouteIfSlow (agora#94): for-you and /threads log their
// stage breakdown only past 500 ms, so the log keeps the calls worth a look.
const (
	ForYouSlowThreshold     = 500 * time.Millisecond
	ThreadsSlowThreshold    = 500 * time.Millisecond
	UiSessionsSlowThreshold = 500 * time.Millisecond
	UiUsageSlowThreshold    = 500 * time.Millisecond
)

// LogRouteIfSlow is logIfSlow for routes that are not keyed by a thread, a batch or a
// window: one warn entry with every stage and its round trips when the request lasted
// longer than threshold.
func (t *StageTimer) LogRouteIfSlow(logger *slog.Logger, route string, threshold time.Duration) {
	if t == nil || logger == nil {
		return
	}
	total := time.Since(t.start)
	if total < threshold {
		return
	}
	attrs := []any{
		"route", route,
		"db_round_trips", t.counter.Count(),
		"total_ms", total.Milliseconds(),
	}
	slowest := stageRecord{}
	for _, s := range t.stages {
		attrs = append(attrs, "stage_"+s.name+"_ms", s.dur.Milliseconds(), "stage_"+s.name+"_queries", s.queries)
		if s.dur > slowest.dur {
			slowest = s
		}
	}
	attrs = append(attrs, "slowest_stage", slowest.name)
	logger.Warn("slow route", attrs...)
}

// LogWindowIfSlow is logIfSlow for routes keyed by a time window.
func (t *StageTimer) LogWindowIfSlow(logger *slog.Logger, route string, windowHours int) {
	if t == nil || logger == nil {
		return
	}
	total := time.Since(t.start)
	if total < SlowStageThreshold {
		return
	}
	attrs := []any{
		"route", route,
		"window_h", windowHours,
		"db_round_trips", t.counter.Count(),
		"total_ms", total.Milliseconds(),
	}
	slowest := stageRecord{}
	for _, s := range t.stages {
		attrs = append(attrs, "stage_"+s.name+"_ms", s.dur.Milliseconds(), "stage_"+s.name+"_queries", s.queries)
		if s.dur > slowest.dur {
			slowest = s
		}
	}
	attrs = append(attrs, "slowest_stage", slowest.name)
	logger.Warn("slow route", attrs...)
}
