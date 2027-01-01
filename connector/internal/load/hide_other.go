//go:build !windows

package load

import "os/exec"

func hideWindow(*exec.Cmd) {}
