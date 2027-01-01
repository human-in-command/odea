package machine

// Identify a process by its pid AND its start time, never by pid alone: a pid gets reused.

import (
	"os"
	"time"

	"odea/connector/internal/contract"
)

type Shutdown int

const (
	ShutdownAlreadyDone Shutdown = iota
	ShutdownTermed
	ShutdownKilled
)

func (a Shutdown) String() string {
	switch a {
	case ShutdownTermed:
		return "SIGTERM"
	case ShutdownKilled:
		return "SIGKILL"
	}
	return "already exited"
}

// False on Windows: no process group and no SIGTERM there, only a brutal TerminateProcess that misses the children.
func ShutdownSupported() bool { return shutdownSupported }

const step = 100 * time.Millisecond

// The signal goes to the process group only when pid leads it: a `claude rc` conversation shares its host's group and must not take the host down.
// Never the connector's own group.
func Stop(m contract.Machine, pid int, start string, timeout time.Duration) (Shutdown, error) {
	if pid <= 1 {
		return ShutdownAlreadyDone, contract.NewRefusal("invalid pid: %d", pid)
	}
	if pid == os.Getpid() {
		return ShutdownAlreadyDone, contract.NewRefusal("pid %d: the connector itself", pid)
	}
	if start == "" {
		return ShutdownAlreadyDone, contract.NewRefusal("pid %d: unknown start time, never stopping on pid alone", pid)
	}
	if !shutdownSupported {
		return ShutdownAlreadyDone, contract.NotSupported("process shutdown")
	}
	d, err := m.ProcessStart(pid)
	if err != nil {
		return ShutdownAlreadyDone, err
	}
	if d == "" || Zombie(pid) {
		return ShutdownAlreadyDone, nil
	}
	if d != start {
		return ShutdownAlreadyDone, contract.NewRefusal("pid %d reused (start %s, expected %s): nothing stopped", pid, d, start)
	}
	target := signalTarget(pid)
	if err := signalProcess(target, false); err != nil {
		return ShutdownAlreadyDone, err
	}
	if awaitExit(m, pid, start, timeout) {
		return ShutdownTermed, nil
	}
	// Checked again right before SIGKILL: awaitExit has just seen it alive
	// and the same.
	if err := signalProcess(target, true); err != nil {
		return ShutdownAlreadyDone, err
	}
	if awaitExit(m, pid, start, 2*time.Second) {
		return ShutdownKilled, nil
	}
	return ShutdownKilled, contract.NewFailure("pid %d still alive after SIGKILL", pid)
}

func stillSame(m contract.Machine, pid int, start string) bool {
	d, err := m.ProcessStart(pid)
	return err == nil && d != "" && d == start && !Zombie(pid)
}

func awaitExit(m contract.Machine, pid int, start string, timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for {
		if !stillSame(m, pid, start) {
			return true
		}
		if !time.Now().Before(end) {
			return false
		}
		time.Sleep(step)
	}
}
