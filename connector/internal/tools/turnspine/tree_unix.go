//go:build !windows

package turnspine

// The process tree of a turn outside Windows: its own process group, killed as
// a whole, SIGTERM then SIGKILL.

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"odea/connector/internal/machine"
)

// Prepare: the turn runs in its own process group.
func Prepare(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// HideWindow: no-op outside Windows.
func HideWindow(*exec.Cmd) {}

// ReapChild: waits for a child process that is ours.
func ReapChild(pid int) error {
	if pid <= 0 {
		return errors.New("no child to reap")
	}
	var ws syscall.WaitStatus
	_, err := syscall.Wait4(pid, &ws, 0, nil)
	return err
}

// WaitWriters: waits until the process group no longer holds the output files.
func WaitWriters(pid int) {
	if pid <= 0 {
		return
	}
	end := time.Now().Add(OutputsWait)
	for time.Now().Before(end) {
		if syscall.Kill(-pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

const stopGrace = 5 * time.Second

// StopPid: kills a process group (and any detached turn descendants/scope),
// SIGTERM then SIGKILL.
func StopPid(pid int) error {
	if pid <= 0 {
		return nil
	}
	targets := captureTurnTargets(pid)
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	targets.signalAll(syscall.SIGTERM, pid)
	end := time.Now().Add(stopGrace)
	for time.Now().Before(end) {
		if syscall.Kill(-pid, 0) != nil && !targets.anyAlive(pid) {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	targets.signalAll(syscall.SIGKILL, pid)
	return nil
}

// StopTree: kills the turn's process tree (and any detached turn
// descendants/scope), SIGTERM then SIGKILL.
func StopTree(c *exec.Cmd, done <-chan struct{}) error {
	pid := c.Process.Pid
	targets := captureTurnTargets(pid)
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		_ = c.Process.Kill()
	}
	targets.signalAll(syscall.SIGTERM, pid)
	deadline := time.Now().Add(stopGrace)
	select {
	case <-done:
		if !targets.anyAlive(pid) {
			return nil
		}
	case <-time.After(stopGrace):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		targets.signalAll(syscall.SIGKILL, pid)
		return nil
	}
	for time.Now().Before(deadline) {
		if !targets.anyAlive(pid) {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	targets.signalAll(syscall.SIGKILL, pid)
	return nil
}

// ActiveTree: whether the turn's process is still running.
func ActiveTree(c *exec.Cmd) bool {
	if c == nil || c.Process == nil {
		return false
	}
	pid := c.Process.Pid
	if LeaderExited(pid) {
		return false
	}
	return syscall.Kill(-pid, 0) == nil
}

// LeaderState: the state field of /proc/<pid>/stat.
func LeaderState(line string) string {
	_, c, err := machine.StatFields(line)
	if err != nil || len(c) == 0 {
		return ""
	}
	return c[0]
}

// LeaderExited: whether the group leader is a zombie.
func LeaderExited(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	return LeaderState(string(b)) == "Z"
}
