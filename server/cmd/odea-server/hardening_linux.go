//go:build linux

package main

import (
	"fmt"
	"log/slog"
	"syscall"
)

const prSetDumpable = 4

func setProcessNonDumpable() error {
	_, _, errno := syscall.Syscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0)
	if errno != 0 {
		return fmt.Errorf("prctl PR_SET_DUMPABLE: %w", errno)
	}
	return nil
}

func hardenProcess(logger *slog.Logger) {
	if err := setProcessNonDumpable(); err != nil && logger != nil {
		logger.Warn("process dumpable hardening unavailable", slog.String("error", err.Error()))
	}
}
