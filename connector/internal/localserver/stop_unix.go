//go:build !windows

package localserver

import (
	"context"
	"errors"
	"os/signal"
	"syscall"
)

const (
	WindowsServerStopEventPrefix     = `Local\odea-server-stop-`
	WindowsSupervisorStopEventPrefix = `Local\odea-server-supervisor-stop-`
)

func signalServerGracefulStop(pid int) error {
	if pid <= 1 {
		return nil
	}
	err := syscall.Kill(pid, syscall.SIGTERM)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func signalSupervisorGracefulStop(pid int) error {
	return signalServerGracefulStop(pid)
}

func forceKillProcess(pid int) error {
	if pid <= 1 {
		return nil
	}
	err := syscall.Kill(pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func ownedByAnotherUser(pid int) bool {
	return errors.Is(syscall.Kill(pid, 0), syscall.EPERM)
}

func notifySupervisorStopContext(parent context.Context) (context.Context, func()) {
	return signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM)
}
