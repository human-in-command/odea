//go:build windows

package zcode

// Windows: the engine's tree (engine, MCP, node_repl) is stopped by taskkill /T /F,
// since TerminateProcess does not kill children.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
)

// No process group on Windows: the engine starts without a window, and its tree is
// stopped by killGroupOf.
func newGroup(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func killGroupOf(pid int) {
	if pid <= 0 {
		return
	}
	tk := "taskkill.exe"
	if r := os.Getenv("SystemRoot"); r != "" {
		tk = filepath.Join(r, "System32", "taskkill.exe")
	}
	k := exec.Command(tk, "/PID", strconv.Itoa(pid), "/T", "/F")
	newGroup(k)
	_ = k.Run()
}

// Breakaway from the scheduled task's job is attempted, falling back into the job when
// refused. On a tested machine the job refuses it, and the fallback holds: schtasks /End
// does not end the relay and its engine, which survive the restart (tested).
func startRelay(build func() *exec.Cmd) (*exec.Cmd, error) {
	launch := func(flags uint32) (*exec.Cmd, error) {
		c := build()
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
		return c, c.Start()
	}
	base := uint32(windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS)
	c, err := launch(base | windows.CREATE_BREAKAWAY_FROM_JOB)
	if err != nil && errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		c, err = launch(base)
	}
	return c, err
}
