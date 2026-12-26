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
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(pid, syscall.SIGTERM)
	end := time.Now().Add(4 * time.Second)
	for time.Now().Before(end) {
		if !alive() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	if alive() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

func stopTree(c *exec.Cmd, done <-chan struct{}) error { return turnspine.StopTree(c, done) }
