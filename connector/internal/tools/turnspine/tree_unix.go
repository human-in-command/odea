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

// turnTargetSet: what a stop signals besides the leader's process group — the
// turn's detached descendants and its dedicated scope (see tree_linux.go).
type turnTargetSet interface {
	signalAll(sig syscall.Signal, leaderPID int)
	anyAlive(leaderPID int) bool
}

// stopEnv: the system calls of a stop, injectable so the SIGTERM → SIGKILL
// escalation is unit tested without a real process or a real wait.
type stopEnv struct {
	kill    func(pid int, sig syscall.Signal) error // a negative pid is a process group
	capture func(pid int) turnTargetSet
	now     func() time.Time
	sleep   func(time.Duration)
	after   func(time.Duration) <-chan time.Time
}

var systemStop = stopEnv{
	kill:    func(pid int, sig syscall.Signal) error { return syscall.Kill(pid, sig) },
	capture: func(pid int) turnTargetSet { return captureTurnTargets(pid) },
	now:     time.Now,
	sleep:   time.Sleep,
	after:   time.After,
}

// StopPid: kills a process group (and any detached turn descendants/scope),
// SIGTERM then SIGKILL.
func StopPid(pid int) error {
	if pid <= 0 {
		return nil
	}
	return stopPid(systemStop, pid)
}

func stopPid(env stopEnv, pid int) error {
	targets := env.capture(pid)
	if err := env.kill(-pid, syscall.SIGTERM); err != nil {
		_ = env.kill(pid, syscall.SIGKILL)
	}
	targets.signalAll(syscall.SIGTERM, pid)
	end := env.now().Add(stopGrace)
	for env.now().Before(end) {
		if env.kill(-pid, 0) != nil && !targets.anyAlive(pid) {
			return nil
		}
		env.sleep(20 * time.Millisecond)
	}
	_ = env.kill(-pid, syscall.SIGKILL)
	targets.signalAll(syscall.SIGKILL, pid)
	return nil
}

// StopTree: kills the turn's process tree (and any detached turn
// descendants/scope), SIGTERM then SIGKILL.
func StopTree(c *exec.Cmd, done <-chan struct{}) error {
	return stopTree(systemStop, c.Process.Pid, func() { _ = c.Process.Kill() }, done)
}

func stopTree(env stopEnv, pid int, killLeader func(), done <-chan struct{}) error {
	targets := env.capture(pid)
	if err := env.kill(-pid, syscall.SIGTERM); err != nil {
		killLeader()
	}
	targets.signalAll(syscall.SIGTERM, pid)
	deadline := env.now().Add(stopGrace)
	select {
	case <-done:
		if !targets.anyAlive(pid) {
			return nil
		}
	case <-env.after(stopGrace):
		_ = env.kill(-pid, syscall.SIGKILL)
		targets.signalAll(syscall.SIGKILL, pid)
		return nil
	}
	for env.now().Before(deadline) {
		if !targets.anyAlive(pid) {
			return nil
		}
		env.sleep(20 * time.Millisecond)
	}
	_ = env.kill(-pid, syscall.SIGKILL)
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
