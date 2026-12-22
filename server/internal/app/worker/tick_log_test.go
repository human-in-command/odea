package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	workerports "odea/server/internal/ports/worker"
)

// tickRecorder keeps the loop names and durations the worker reports to its metrics port.
type tickRecorder struct {
	loops     []string
	durations []time.Duration
}

func (r *tickRecorder) ObserveWorkerTick(loop string, d time.Duration) {
	r.loops = append(r.loops, loop)
	r.durations = append(r.durations, d)
}

var _ workerports.TickMetrics = (*tickRecorder)(nil)

// newTickTestService builds a service whose clock moves only when a tick advances it.
func newTickTestService(t *testing.T, buf *bytes.Buffer, clk *stubClock) (*Service, *tickRecorder) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(buf, nil))
	svc := newTestService(nil, Stores{}, nil, nil, clk, logger, Config{DisableSweeper: true})
	rec := &tickRecorder{}
	svc.SetTickMetrics(rec)
	return svc, rec
}

// tickTaking returns a tick that takes d on the clock and returns n effects and err.
func tickTaking(clk *stubClock, d time.Duration, n int, err error) func(context.Context) (int, error) {
	return func(context.Context) (int, error) {
		clk.now = clk.now.Add(d)
		return n, err
	}
}

func TestSlowTickWithoutEffectIsLogged(t *testing.T) {
	var buf bytes.Buffer
	clk := &stubClock{now: time.Unix(1_000, 0)}
	svc, _ := newTickTestService(t, &buf, clk)

	svc.runTick(context.Background(), "sweeper", tickTaking(clk, 1500*time.Millisecond, 0, nil))

	out := buf.String()
	for _, want := range []string{`msg="worker loop tick completed"`, "loop=sweeper", "effects=0", "duration_ms=1500"} {
		if !strings.Contains(out, want) {
			t.Fatalf("slow tick line misses %q:\n%s", want, out)
		}
	}
}

func TestFastTickWithoutEffectStaysSilent(t *testing.T) {
	var buf bytes.Buffer
	clk := &stubClock{now: time.Unix(1_000, 0)}
	svc, _ := newTickTestService(t, &buf, clk)

	svc.runTick(context.Background(), "wakeups", tickTaking(clk, 900*time.Millisecond, 0, nil))

	if buf.Len() != 0 {
		t.Fatalf("fast quiet tick logged:\n%s", buf.String())
	}
}

func TestTickOfExactlyThresholdWithoutEffectStaysSilent(t *testing.T) {
	var buf bytes.Buffer
	clk := &stubClock{now: time.Unix(1_000, 0)}
	svc, _ := newTickTestService(t, &buf, clk)

	svc.runTick(context.Background(), "wakeups", tickTaking(clk, slowTickThreshold, 0, nil))

	if buf.Len() != 0 {
		t.Fatalf("tick of exactly the threshold logged:\n%s", buf.String())
	}
}

func TestTickWithEffectGainsDuration(t *testing.T) {
	var buf bytes.Buffer
	clk := &stubClock{now: time.Unix(1_000, 0)}
	svc, _ := newTickTestService(t, &buf, clk)

	svc.runTick(context.Background(), "gateways", tickTaking(clk, 10*time.Millisecond, 3, nil))

	out := buf.String()
	for _, want := range []string{"loop=gateways", "effects=3", "duration_ms=10"} {
		if !strings.Contains(out, want) {
			t.Fatalf("tick with effect misses %q:\n%s", want, out)
		}
	}
}

func TestFailedTickLogsItsDuration(t *testing.T) {
	var buf bytes.Buffer
	clk := &stubClock{now: time.Unix(1_000, 0)}
	svc, _ := newTickTestService(t, &buf, clk)

	svc.runTick(context.Background(), "credit_failover", tickTaking(clk, 2*time.Second, 0, errors.New("lock lost")))

	out := buf.String()
	for _, want := range []string{`msg="worker loop tick failed"`, "loop=credit_failover", "duration_ms=2000", `error="lock lost"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("failed tick line misses %q:\n%s", want, out)
		}
	}
}

func TestEveryReturnedTickIsRecordedWithItsDuration(t *testing.T) {
	var buf bytes.Buffer
	clk := &stubClock{now: time.Unix(1_000, 0)}
	svc, rec := newTickTestService(t, &buf, clk)

	svc.runTick(context.Background(), "wakeups", tickTaking(clk, 10*time.Millisecond, 0, nil))
	svc.runTick(context.Background(), "wakeups", tickTaking(clk, 2*time.Second, 0, errors.New("boom")))

	if len(rec.loops) != 2 || rec.loops[0] != "wakeups" || rec.loops[1] != "wakeups" {
		t.Fatalf("recorded loops = %v, want two wakeups ticks", rec.loops)
	}
	if rec.durations[0] != 10*time.Millisecond || rec.durations[1] != 2*time.Second {
		t.Fatalf("recorded durations = %v, want [10ms 2s]", rec.durations)
	}
}

func TestTickInterruptedByShutdownIsNotObservedNorLogged(t *testing.T) {
	var buf bytes.Buffer
	clk := &stubClock{now: time.Unix(1_000, 0)}
	svc, rec := newTickTestService(t, &buf, clk)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	svc.runTick(ctx, "wakeups", tickTaking(clk, 2*time.Second, 0, context.Canceled))

	if len(rec.loops) != 0 {
		t.Fatalf("interrupted tick recorded: loops=%v durations=%v", rec.loops, rec.durations)
	}
	if buf.Len() != 0 {
		t.Fatalf("interrupted tick logged:\n%s", buf.String())
	}
}

func TestTickLogRule(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		effects int
		dur     time.Duration
		want    bool
	}{
		{name: "quiet and fast", effects: 0, dur: 10 * time.Millisecond, want: false},
		{name: "exactly the threshold", effects: 0, dur: time.Second, want: false},
		{name: "slow without effect", effects: 0, dur: time.Second + time.Millisecond, want: true},
		{name: "effect when fast", effects: 1, dur: 0, want: true},
	}
	for _, tc := range cases {
		if got := tickIsLogged(tc.effects, tc.dur); got != tc.want {
			t.Fatalf("%s: tickIsLogged(%d, %v) = %v, want %v", tc.name, tc.effects, tc.dur, got, tc.want)
		}
	}
}
