package worker

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

// lockStubWorkerRepo releases or holds its advisory lock on demand; every other
// repository method stays unimplemented because the tested paths never reach it.
type lockStubWorkerRepo struct {
	testAllWorkerPorts
	acquired bool
	onLock   func()
}

func (r *lockStubWorkerRepo) WithAdvisoryLock(_ context.Context, _ int64, fn func(ctx context.Context) error) (bool, error) {
	if r.onLock != nil {
		r.onLock()
	}
	if !r.acquired {
		return false, nil
	}
	return true, fn(context.Background())
}

func newLoopTestService(t *testing.T, repo testAllWorkerPorts, buf *bytes.Buffer) *Service {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(buf, nil))
	return newTestService(nil, repo, nil, nil, nil, logger, Config{DisableSweeper: true})
}

func TestServiceRunShutsDownCleanly(t *testing.T) {
	t.Parallel()

	var (
		once   sync.Once
		ticked = make(chan struct{})
	)
	repo := &lockStubWorkerRepo{
		acquired: false,
		onLock: func() {
			once.Do(func() { close(ticked) })
		},
	}
	svc := newTestService(nil, repo, nil, nil, nil, slog.New(slog.DiscardHandler), Config{
		FastInterval:    5 * time.Millisecond,
		SweeperInterval: 5 * time.Millisecond,
		StaggerLoops:    false,
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.Run(ctx)
	}()

	select {
	case <-ticked:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("Service.Run never ran a tick before timeout")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Service.Run did not exit cleanly after context cancellation")
	}
}

func TestRunPeriodicLoopRecoversFromPanickingTick(t *testing.T) {
	var buf bytes.Buffer
	s := newLoopTestService(t, &lockStubWorkerRepo{acquired: true}, &buf)

	ticks := make(chan struct{}, 16)
	fn := func(context.Context) (int, error) {
		select {
		case ticks <- struct{}{}:
		default:
		}
		panic("boom")
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.runPeriodicLoop(ctx, "panic_loop", time.Millisecond, 0, fn)
	}()

	// The loop must keep its cadence across several panicking ticks; without
	// the recover, the first panic would crash the whole test process.
	for i := 0; i < 3; i++ {
		select {
		case <-ticks:
		case <-time.After(5 * time.Second):
			t.Fatalf("tick %d never ran: the loop died on an earlier panic", i+1)
		}
	}
	cancel()
	<-done

	out := buf.String()
	if n := strings.Count(out, `msg="worker loop tick panicked"`); n < 3 {
		t.Fatalf("logged panics = %d, want >= 3:\n%s", n, out)
	}
	if !strings.Contains(out, "loop=panic_loop") || !strings.Contains(out, "panic=boom") {
		t.Fatalf("panic log misses loop or panic value:\n%s", out)
	}
}

func TestWithTickLockReportsOnlyRepeatedSkips(t *testing.T) {
	var buf bytes.Buffer
	repo := &lockStubWorkerRepo{acquired: false}
	s := newLoopTestService(t, repo, &buf)
	ctx := context.Background()

	// Two consecutive skips are normal mutual exclusion and stay silent.
	for i := 1; i <= 2; i++ {
		n, err := s.RunSweeperTick(ctx)
		if err != nil {
			t.Fatalf("RunSweeperTick() #%d error = %v", i, err)
		}
		if n != 0 {
			t.Fatalf("RunSweeperTick() #%d = %d, want 0", i, n)
		}
		if strings.Contains(buf.String(), "skipped repeatedly") {
			t.Fatalf("skip #%d reported although a single skip is normal:\n%s", i, buf.String())
		}
	}

	// From the third consecutive skip on, the halted sweep says so.
	if _, err := s.RunSweeperTick(ctx); err != nil {
		t.Fatalf("RunSweeperTick() #3 error = %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, `msg="worker loop tick skipped repeatedly, advisory lock held by another instance"`) {
		t.Fatalf("third consecutive skip not reported:\n%s", out)
	}
	if !strings.Contains(out, "loop=sweeper") || !strings.Contains(out, "consecutive_skips=3") {
		t.Fatalf("skip report misses loop or count:\n%s", out)
	}

	// A tick that runs again resets the counter: two later skips stay silent.
	repo.acquired = true
	if _, err := s.withTickLock(ctx, "sweeper", lockKeySweeper, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("withTickLock() after reset error = %v", err)
	}
	repo.acquired = false
	for i := 1; i <= 2; i++ {
		if _, err := s.withTickLock(ctx, "sweeper", lockKeySweeper, func(context.Context) error { return nil }); err != nil {
			t.Fatalf("withTickLock() skip #%d error = %v", i, err)
		}
	}
	if n := strings.Count(buf.String(), "skipped repeatedly"); n != 1 {
		t.Fatalf("skip reports = %d, want 1 (counter must reset after a full tick):\n%s", n, buf.String())
	}
}
