package localserver

import (
	"context"
	"fmt"
	"os"
	"time"
)

type processState int

const (
	processGone processState = iota
	processOurs
	processUnidentified
)

type processReader interface {
	ProcessAlive(pid int, start string) (bool, error)
	CommandLine(pid int) ([]string, error)
}

func readProcessState(host processReader, pid int, identity processIdentity) processState {
	if pid <= 1 {
		return processGone
	}
	if alive, err := host.ProcessAlive(pid, ""); err != nil {
		return processUnidentified
	} else if !alive {
		return processGone
	}
	argv, err := host.CommandLine(pid)
	if err == nil && len(argv) > 0 {
		if identity.matches(argv) {
			return processOurs
		}
		return processGone
	}
	if alive, err := host.ProcessAlive(pid, ""); err == nil && !alive {
		return processGone
	}
	return processUnidentified
}

func leftRunningError(state processState, pid int, pidPath string) error {
	if state == processOurs {
		return fmt.Errorf("process %d recorded in %s is still running", pid, pidPath)
	}
	return fmt.Errorf("process %d recorded in %s is alive but cannot be identified, so it was left untouched; check what it is, and delete this file only if it is not part of the Odea server", pid, pidPath)
}

type processStopper struct {
	processes ProcessController
	sleep     func(ctx context.Context, delay time.Duration) error
	now       func() time.Time
}

func (s processStopper) waitGone(ctx context.Context, pid int, identity processIdentity, timeout time.Duration) processState {
	deadline := s.now().Add(timeout)
	for {
		state := s.processes.State(pid, identity)
		if state == processGone || !s.now().Before(deadline) {
			return state
		}
		if err := s.sleep(ctx, 100*time.Millisecond); err != nil {
			return state
		}
	}
}

func (s processStopper) stopRecorded(ctx context.Context, pidPath string, identity processIdentity, signal func(pid int) error, grace time.Duration) error {
	if err := s.stopKeepingRecord(ctx, pidPath, identity, signal, grace); err != nil {
		return err
	}
	_ = os.Remove(pidPath)
	return nil
}

func (s processStopper) stopKeepingRecord(ctx context.Context, pidPath string, identity processIdentity, signal func(pid int) error, grace time.Duration) error {
	pid := readPIDFile(pidPath)
	state := s.processes.State(pid, identity)
	if state == processOurs {
		_ = signal(pid)
		state = s.waitGone(ctx, pid, identity, grace)
	}
	if state == processOurs {
		_ = s.processes.ForceKill(pid)
		state = s.waitGone(ctx, pid, identity, 5*time.Second)
	}
	if state != processGone {
		return leftRunningError(state, pid, pidPath)
	}
	return nil
}
