//go:build darwin

package turnspine

import (
	"os"
	"syscall"

	"odea/connector/internal/machine"
)

type turnTargets struct{ pids []int }

func captureTurnTargets(pid int) turnTargets {
	if pid <= 1 {
		return turnTargets{}
	}
	return turnTargets{pids: machine.Descendants(pid)}
}

func (t turnTargets) signalAll(sig syscall.Signal, leaderPID int) {
	for _, pid := range t.pids {
		if pid != leaderPID && pid != os.Getpid() {
			_ = syscall.Kill(pid, sig)
		}
	}
}

func (t turnTargets) anyAlive(leaderPID int) bool {
	for _, pid := range t.pids {
		if pid != leaderPID && pid != os.Getpid() && !LeaderExited(pid) && syscall.Kill(pid, 0) == nil {
			return true
		}
	}
	return false
}
