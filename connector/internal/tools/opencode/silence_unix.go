//go:build !windows

package opencode

import "syscall"

// No SIGTERM: a turn that wrote nothing has nothing to save, and a late write must
// not overwrite the stop event in its output.
func stopPID(pid int) {
	if syscall.Kill(-pid, syscall.SIGKILL) != nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}
