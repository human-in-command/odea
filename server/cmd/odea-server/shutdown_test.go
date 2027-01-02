package main

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"go.uber.org/goleak"
)

func TestNotifyShutdownContextCancelsCleanly(t *testing.T) {
	defer goleak.VerifyNone(t)

	parent, cancelParent := context.WithCancel(context.Background())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	ctx, stop := notifyShutdownContext(parent, logger)
	cancelParent()
	<-ctx.Done()
	stop()
	stop()
}

func TestPlatformGracefulShutdown(t *testing.T) {
	runPlatformGracefulShutdownTests(t)
}
