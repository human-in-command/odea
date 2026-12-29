//go:build linux

package machine

import (
	"errors"
	"fmt"
	"net"
	"os"
	"time"
)

// SystemdNotify sends a state notification datagram to systemd's NOTIFY_SOCKET.
// It is a clean no-op when NOTIFY_SOCKET is unset or state is empty.
func SystemdNotify(state string) error {
	return notifySystemdSocket(os.Getenv("NOTIFY_SOCKET"), state)
}

func notifySystemdSocket(socketPath, state string) error {
	if socketPath == "" || state == "" {
		return nil
	}
	addrName, err := resolveNotifySocketAddr(socketPath)
	if err != nil {
		return err
	}
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: addrName, Net: "unixgram"})
	if err != nil {
		return fmt.Errorf("sd_notify dial %q: %w", socketPath, err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write([]byte(state)); err != nil {
		return fmt.Errorf("sd_notify write %q: %w", socketPath, err)
	}
	return nil
}

func resolveNotifySocketAddr(socketPath string) (string, error) {
	switch socketPath[0] {
	case '/':
		return socketPath, nil
	case '@':
		if len(socketPath) == 1 {
			return "", errors.New("sd_notify: empty abstract socket name")
		}
		return "\x00" + socketPath[1:], nil
	default:
		return "", fmt.Errorf("sd_notify: unsupported NOTIFY_SOCKET %q", socketPath)
	}
}

// WatchdogInterval returns half of systemd's WATCHDOG_USEC interval when
// enabled for the current process, or 0 otherwise.
func WatchdogInterval() time.Duration {
	return parseWatchdogInterval(os.Getenv("WATCHDOG_USEC"), os.Getenv("WATCHDOG_PID"), os.Getpid())
}
