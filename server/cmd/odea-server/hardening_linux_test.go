//go:build linux

package main

import (
	"fmt"
	"io"
	"log/slog"
	"syscall"
	"testing"
)

const prGetDumpable = 3

func getProcessDumpable() (uintptr, error) {
	val, _, errno := syscall.Syscall(syscall.SYS_PRCTL, prGetDumpable, 0, 0)
	if errno != 0 {
		return 0, fmt.Errorf("prctl PR_GET_DUMPABLE: %w", errno)
	}
	return val, nil
}

func runPlatformHardeningTests(t *testing.T) {
	t.Run("sets PR_SET_DUMPABLE to zero", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		hardenProcess(logger)

		dumpable, err := getProcessDumpable()
		if err != nil {
			t.Fatalf("getProcessDumpable: %v", err)
		}
		if dumpable != 0 {
			t.Fatalf("PR_GET_DUMPABLE = %d, want 0", dumpable)
		}
	})
}
