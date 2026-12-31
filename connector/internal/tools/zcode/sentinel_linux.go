//go:build linux

package zcode

import (
	"os/exec"
	"syscall"
)

// The pgid is the engine's pid: the engine and its children (MCP, node_repl) stop together.
func newGroup(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func killGroupOf(pid int) { _ = syscall.Kill(-pid, syscall.SIGKILL) }

// The relay runs in its own session; the systemd scope (offService) takes it out of the
// service group.
func startRelay(build func() *exec.Cmd) (*exec.Cmd, error) {
	c := build()
	newGroup(c)
	return c, c.Start()
}
