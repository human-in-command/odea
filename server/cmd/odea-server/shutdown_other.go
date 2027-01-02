//go:build !windows

package main

import (
	"context"
	"log/slog"
	"os/signal"
	"syscall"
)

func notifyShutdownContext(parent context.Context, _ *slog.Logger) (context.Context, func()) {
	return signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM)
}
