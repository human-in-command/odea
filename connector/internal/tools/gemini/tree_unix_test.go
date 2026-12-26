//go:build !windows

package gemini

import (
	"os/exec"
	"slices"
	"syscall"
	"testing"
	"time"
)

// TestPrepareTreeSetsPgid verifies prepareTree delegates process-group setup
// to turnspine.Prepare (#2549).
func TestPrepareTreeSetsPgid(t *testing.T) {
	cmd := &exec.Cmd{}
	prepareTree(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		t.Fatalf("expected prepareTree to set Setpgid via turnspine.Prepare, got %+v", cmd.SysProcAttr)
	}
}

func TestStopRelayProcess(t *testing.T) {
	type sig struct {
		pid int
		s   syscall.Signal
	}
	run := func(pid int, diesOnTerm bool) ([]sig, time.Duration) {
		var got []sig
		alive := true
		start := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
		now := start
		stopRelayProcessWith(pid, func() bool { return alive },
			func(p int, s syscall.Signal) error {
				got = append(got, sig{p, s})
				if diesOnTerm && s == syscall.SIGTERM {
					alive = false
				}
				return nil
			},
			func() time.Time { return now },
			func(d time.Duration) { now = now.Add(d) },
		)
		return got, now.Sub(start)
	}

	if got, _ := run(0, false); len(got) != 0 {
		t.Fatalf("expected no signal for pid <= 0, got %v", got)
	}
	if got, elapsed := run(42, true); !slices.Equal(got, []sig{{42, syscall.SIGTERM}}) || elapsed != 0 {
		t.Fatalf("expected single SIGTERM without sleep when relay exits, got %v elapsed=%v", got, elapsed)
	}
	if got, elapsed := run(42, false); !slices.Equal(got, []sig{{42, syscall.SIGTERM}, {42, syscall.SIGKILL}}) || elapsed < 4*time.Second {
		t.Fatalf("expected SIGTERM then SIGKILL after 4s grace, got %v elapsed=%v", got, elapsed)
	}
}
