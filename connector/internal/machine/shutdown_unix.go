//go:build unix

package machine

import (
	"errors"
	"syscall"
)

const shutdownSupported = true

func signalTarget(pid int) int {
	g, err := syscall.Getpgid(pid)
	if err != nil || g != pid || g == syscall.Getpgrp() {
		return pid
	}
	return -pid
}

func signalProcess(target int, strong bool) error {
	s := syscall.SIGTERM
	if strong {
		s = syscall.SIGKILL
	}
	if err := syscall.Kill(target, s); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}
