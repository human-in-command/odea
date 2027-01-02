//go:build !linux

package main

import (
	"io"
	"log/slog"
	"testing"
)

func runPlatformHardeningTests(t *testing.T) {
	t.Run("non-linux hardening is a clean no-op", func(t *testing.T) {
		if err := setProcessNonDumpable(); err != nil {
			t.Fatalf("setProcessNonDumpable: %v", err)
		}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		hardenProcess(logger)
	})
}
