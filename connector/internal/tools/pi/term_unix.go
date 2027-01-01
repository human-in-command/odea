//go:build !windows

package pi

import "syscall"

// Pi finishes its pending work on SIGTERM, then exits.
func terminatePid(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }
