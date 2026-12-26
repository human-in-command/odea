//go:build !windows

package gemini

// The process tree of an agy acp server outside Windows: delegates tree and
// scope-cgroup cleanup to turnspine so PTY setsid() children are stopped too.

import (
	"os/exec"
	"syscall"
	"time"

	"odea/connector/internal/tools/turnspine"
)

func prepareTree(c *exec.Cmd) { turnspine.Prepare(c) }

func hideWindow(c *exec.Cmd) { turnspine.HideWindow(c) }

// stopPid: stops the engine's process group, its detached descendants, and its
// dedicated systemd scope cgroup.
func stopPid(pid int) error { return turnspine.StopPid(pid) }

// stopRelayProcess: sends SIGTERM to the detached relay (which then cleanly
// cuts its engine's group), waits up to 4 s for its exit, then sends SIGKILL if it
// is still alive.
func stopRelayProcess(pid int, alive func() bool) {
	stopRelayProcessWith(pid, alive, syscall.Kill, time.Now, time.Sleep)
}

func stopRelayProcessWith(pid int, alive func() bool, kill func(int, syscall.Signal) error, now func() time.Time, sleep func(time.Duration)) {
	if pid <= 0 {
		return
	}
	_ = kill(pid, syscall.SIGTERM)
	end := now().Add(4 * time.Second)
	for now().Before(end) {
		if !alive() {
			return
		}
		sleep(25 * time.Millisecond)
	}
	if alive() {
		_ = kill(pid, syscall.SIGKILL)
	}
}

func stopTree(c *exec.Cmd, done <-chan struct{}) error { return turnspine.StopTree(c, done) }
