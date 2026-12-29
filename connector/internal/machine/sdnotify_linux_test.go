//go:build linux

package machine

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSystemdNotifyNoSocketIsNoop(t *testing.T) {
	t.Setenv("NOTIFY_SOCKET", "")
	if err := SystemdNotify("READY=1"); err != nil {
		t.Fatalf("expected no-op when NOTIFY_SOCKET is unset, got %v", err)
	}
}

func TestSystemdNotifyFilesystemSocket(t *testing.T) {
	sockPath := filepath.Join(t.TempDir(), "notify.sock")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: sockPath, Net: "unixgram"})
	if err != nil {
		t.Fatalf("listen unixgram: %v", err)
	}
	defer conn.Close()

	t.Setenv("NOTIFY_SOCKET", sockPath)
	if err := SystemdNotify("READY=1"); err != nil {
		t.Fatalf("SystemdNotify(READY=1): %v", err)
	}
	if err := SystemdNotify("WATCHDOG=1"); err != nil {
		t.Fatalf("SystemdNotify(WATCHDOG=1): %v", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 64)
	for _, want := range []string{"READY=1", "WATCHDOG=1"} {
		size, _, err := conn.ReadFrom(buf)
		if err != nil {
			t.Fatalf("read datagram (%s): %v", want, err)
		}
		if got := string(buf[:size]); got != want {
			t.Errorf("got datagram %q, want %q", got, want)
		}
	}
}

func TestSystemdNotifyAbstractSocket(t *testing.T) {
	abstractName := fmt.Sprintf("odea-sdnotify-test-%d-%d", os.Getpid(), time.Now().UnixNano())
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: "\x00" + abstractName, Net: "unixgram"})
	if err != nil {
		t.Fatalf("listen abstract unixgram socket: %v", err)
	}
	defer conn.Close()

	t.Setenv("NOTIFY_SOCKET", "@"+abstractName)
	if err := SystemdNotify("READY=1"); err != nil {
		t.Fatalf("SystemdNotify abstract: %v", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 64)
	size, _, err := conn.ReadFrom(buf)
	if err != nil {
		t.Fatalf("read abstract datagram: %v", err)
	}
	if got := string(buf[:size]); got != "READY=1" {
		t.Errorf("got %q, want READY=1", got)
	}
}

func TestWatchdogIntervalFromEnv(t *testing.T) {
	t.Setenv("WATCHDOG_USEC", "120000000")
	t.Setenv("WATCHDOG_PID", "")
	if got := WatchdogInterval(); got != 60*time.Second {
		t.Fatalf("got %v, want 60s", got)
	}
	t.Setenv("WATCHDOG_PID", fmt.Sprintf("%d", os.Getpid()+1))
	if got := WatchdogInterval(); got != 0 {
		t.Fatalf("expected 0 for mismatched WATCHDOG_PID, got %v", got)
	}
}
