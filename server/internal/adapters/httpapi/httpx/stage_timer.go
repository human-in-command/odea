package httpx

import (
	"context"
	"time"

	"odea/server/internal/dbtrace"
)

// SlowRequestThreshold is the duration from which a request is logged at warn
// level, with the stages its handler measured.
const SlowRequestThreshold = 500 * time.Millisecond

type stageTimerKey struct{}
type timerSlotKey struct{}

// timerSlot hands the handler's timer back to the middleware that writes the
// request line, so a slow request is reported once.
type timerSlot struct{ timer *StageTimer }

type stageRecord struct {
	name    string
	dur     time.Duration
	queries int64 // PostgreSQL round-trips started during the stage
}

// StageTimer measures consecutive named stages of one request and counts its
// PostgreSQL round-trips. It is used by a single goroutine.
type StageTimer struct {
	last    time.Time
	stages  []stageRecord
	details []any
	counter *dbtrace.Counter
	lastN   int64
}

// NewStageTimer returns a context carrying the timer and a DB round-trip counter.
func NewStageTimer(ctx context.Context) (context.Context, *StageTimer) {
	ctx, counter := dbtrace.WithCounter(ctx)
	t := &StageTimer{last: time.Now(), counter: counter}
	if slot, ok := ctx.Value(timerSlotKey{}).(*timerSlot); ok {
		slot.timer = t
	}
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

// Describe adds what sizes the request (an ID, a batch size) to its slow line,
// as slog key-value pairs. Safe on a nil timer.
func (t *StageTimer) Describe(attrs ...any) {
	if t == nil {
		return
	}
	t.details = append(t.details, attrs...)
}

// logAttrs returns the details, the round-trips and every stage. Safe on a nil timer.
func (t *StageTimer) logAttrs() []any {
	if t == nil {
		return nil
	}
	attrs := append([]any{}, t.details...)
	attrs = append(attrs, "db_round_trips", t.counter.Count())
	slowest := stageRecord{}
	for _, s := range t.stages {
		attrs = append(attrs, "stage_"+s.name+"_ms", s.dur.Milliseconds(), "stage_"+s.name+"_queries", s.queries)
		if s.dur > slowest.dur {
			slowest = s
		}
	}
	return append(attrs, "slowest_stage", slowest.name)
}
