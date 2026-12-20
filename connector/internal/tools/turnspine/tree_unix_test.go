//go:build !windows

package turnspine

import (
	"syscall"
	"testing"
	"time"
)

type sentSignal struct {
	pid int
	sig syscall.Signal
}

// fakeStop: a stop environment with a fake clock (sleeping advances it) and a
// detached target that dies at the signal named by diesAt (0: never).
type fakeStop struct {
	clock     time.Time
	sent      []sentSignal
	groupGone bool
	diesAt    syscall.Signal
	detached  bool // the detached target is alive
}

func (f *fakeStop) env() stopEnv {
	return stopEnv{
		kill: func(pid int, sig syscall.Signal) error {
			if sig != 0 {
				f.sent = append(f.sent, sentSignal{pid, sig})
				f.groupGone = true
			}
			if sig == 0 && f.groupGone {
				return syscall.ESRCH
			}
			return nil
		},
		capture: func(int) turnTargetSet { return f },
		now:     func() time.Time { return f.clock },
		sleep:   func(d time.Duration) { f.clock = f.clock.Add(d) },
		after: func(d time.Duration) <-chan time.Time {
			c := make(chan time.Time)
			return c // never fires: the grace is read from the fake clock
		},
	}
}

func (f *fakeStop) signalAll(sig syscall.Signal, _ int) {
	f.sent = append(f.sent, sentSignal{-999, sig})
	if f.diesAt != 0 && sig == f.diesAt {
		f.detached = false
	}
}

func (f *fakeStop) anyAlive(int) bool { return f.detached }

func (f *fakeStop) count(pid int, sig syscall.Signal) int {
	n := 0
	for _, s := range f.sent {
		if s.pid == pid && s.sig == sig {
			n++
		}
	}
	return n
}

// A detached descendant that ends on SIGTERM is not killed.
func TestStopPidDetachedTargetEndsOnTerm(t *testing.T) {
	t.Parallel()
	f := &fakeStop{detached: true, diesAt: syscall.SIGTERM}
	if err := stopPid(f.env(), 100); err != nil {
		t.Fatal(err)
	}
	if f.count(-100, syscall.SIGTERM) != 1 || f.count(-999, syscall.SIGTERM) != 1 {
		t.Fatalf("SIGTERM goes to the group and to the detached targets: %v", f.sent)
	}
	if f.count(-100, syscall.SIGKILL)+f.count(-999, syscall.SIGKILL) != 0 {
		t.Fatalf("no SIGKILL when everything ended: %v", f.sent)
	}
}

// A detached descendant that ignores SIGTERM is killed after the grace.
func TestStopPidDetachedTargetKilledAfterGrace(t *testing.T) {
	t.Parallel()
	f := &fakeStop{detached: true, diesAt: syscall.SIGKILL}
	if err := stopPid(f.env(), 100); err != nil {
		t.Fatal(err)
	}
	if f.count(-100, syscall.SIGKILL) != 1 || f.count(-999, syscall.SIGKILL) != 1 {
		t.Fatalf("SIGKILL goes to the group and to the detached targets: %v", f.sent)
	}
	if f.clock.Before(time.Time{}.Add(stopGrace)) {
		t.Fatalf("SIGKILL only after the grace window, clock at %v", f.clock)
	}
}

// StopTree: the leader exits at once but a detached child lingers — still
// waited for, then killed.
func TestStopTreeLeaderGoneDetachedLingers(t *testing.T) {
	t.Parallel()
	f := &fakeStop{detached: true, diesAt: syscall.SIGKILL}
	done := make(chan struct{})
	close(done)
	leaderKills := 0
	if err := stopTree(f.env(), 100, func() { leaderKills++ }, done); err != nil {
		t.Fatal(err)
	}
	if f.count(-999, syscall.SIGKILL) != 1 || f.count(-100, syscall.SIGKILL) != 1 {
		t.Fatalf("a lingering detached child is killed after the grace: %v", f.sent)
	}
	if leaderKills != 0 {
		t.Fatalf("the group signal worked, the leader fallback is not used")
	}
}

// StopTree: everything ends on SIGTERM, nothing is killed.
func TestStopTreeEndsOnTerm(t *testing.T) {
	t.Parallel()
	f := &fakeStop{detached: true, diesAt: syscall.SIGTERM}
	done := make(chan struct{})
	close(done)
	if err := stopTree(f.env(), 100, func() {}, done); err != nil {
		t.Fatal(err)
	}
	if f.count(-100, syscall.SIGKILL)+f.count(-999, syscall.SIGKILL) != 0 {
		t.Fatalf("no SIGKILL: %v", f.sent)
	}
}
