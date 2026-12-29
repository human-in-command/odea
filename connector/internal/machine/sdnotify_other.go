//go:build !linux

package machine

import "time"

// SystemdNotify is a no-op outside Linux.
func SystemdNotify(string) error { return nil }

// WatchdogInterval returns 0 outside Linux.
func WatchdogInterval() time.Duration { return 0 }
