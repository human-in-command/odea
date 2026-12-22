//go:build !windows

package load

import "os/exec"

// hideWindow: only Windows opens a window for a program.
func hideWindow(*exec.Cmd) {}
