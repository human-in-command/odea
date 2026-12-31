//go:build !linux

package machine

import "time"

func SystemdNotify(string) error { return nil }

func WatchdogInterval() time.Duration { return 0 }
