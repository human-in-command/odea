//go:build windows

package opencode

import "os"

func stopPID(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}
