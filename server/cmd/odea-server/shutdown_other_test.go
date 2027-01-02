//go:build !windows

package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"go.uber.org/goleak"

	"odea/server/internal/ports"
)

func runPlatformGracefulShutdownTests(t *testing.T) {
	t.Run("signal context drains http server cleanly", func(t *testing.T) {
		defer goleak.VerifyNone(t)

		parent, cancelParent := context.WithCancel(context.Background())
		logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
		ctx, stop := notifyShutdownContext(parent, logger)
		defer stop()

		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		addr := listener.Addr().String()
		clk := ports.NewFakeClock(time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC))

		done := make(chan error, 1)
		go func() {
			done <- run(ctx, config{
				Mode:            modeAll,
				ListenAddr:      addr,
				ShutdownTimeout: 5 * time.Second,
			}, clk, logger, listener)
		}()

		transport := &http.Transport{}
		client := &http.Client{Timeout: 2 * time.Second, Transport: transport}
		resp, err := client.Get("http://" + addr + "/api/v3/health")
		if err != nil {
			cancelParent()
			stop()
			t.Fatalf("GET /api/v3/health: %v", err)
		}
		_ = resp.Body.Close()
		transport.CloseIdleConnections()
		if resp.StatusCode != http.StatusOK {
			cancelParent()
			stop()
			t.Fatalf("GET /api/v3/health status = %d, want 200", resp.StatusCode)
		}

		cancelParent()
		select {
		case runErr := <-done:
			if runErr != nil {
				t.Fatalf("run returned error on shutdown: %v", runErr)
			}
		case <-time.After(5 * time.Second):
			stop()
			t.Fatal("server did not shut down within timeout")
		}
		stop()
	})
}
