package httpx

import (
	"context"
	"log/slog"
	"time"

	"odea/server/internal/dbtrace"
)

// SlowStageThreshold is the total duration above which a staged route logs its
// per-stage breakdown at warn level.
const SlowStageThreshold = 500 * time.Millisecond

type stageTimerKey struct{}

type stageRecord struct {
	name    string
	dur     time.Duration
	queries int64 // PostgreSQL round-trips started during the stage
}

// StageTimer measures consecutive named stages of one request and counts its
// PostgreSQL round-trips. It is used by a single goroutine.
type StageTimer struct {
	start   time.Time
	last    time.Time
	stages  []stageRecord
	counter *dbtrace.Counter
	lastN   int64
}

// NewStageTimer returns a context carrying the timer and a DB round-trip counter.
func NewStageTimer(ctx context.Context) (context.Context, *StageTimer) {
	ctx, counter := dbtrace.WithCounter(ctx)
	now := time.Now()
	t := &StageTimer{start: now, last: now, counter: counter}
	return context.WithValue(ctx, stageTimerKey{}, t), t
}

func StageTimerFromContext(ctx context.Context) *StageTimer {
	t, _ := ctx.Value(stageTimerKey{}).(*StageTimer)
	return t
}

// Mark closes the current stage under name. Safe on a nil timer.
func (t *StageTimer) Mark(name string) {
	if t == nil {
		return
	}
	now := time.Now()
	n := t.counter.Count()
	t.stages = append(t.stages, stageRecord{name: name, dur: now.Sub(t.last), queries: n - t.lastN})
	t.last = now
	t.lastN = n
}

// LogIfSlow emits one warn entry with every stage when the total exceeds the threshold.
func (t *StageTimer) LogIfSlow(logger *slog.Logger, route string, threadID int64, messages int) {
	if t == nil || logger == nil {
		return
	}
	total := time.Since(t.start)
	if total < SlowStageThreshold {
		return
	}
	attrs := []any{
		"route", route,
		"thread_id", threadID,
		"messages", messages,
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
