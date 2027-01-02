//go:build !windows

package localserver

import "os/exec"

func hideCommandWindow(_ *exec.Cmd) {}
