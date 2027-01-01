//go:build windows

package installation

// A running executable cannot be erased on Windows: the folder is erased later by a hidden
// cmd.exe, which waits a few seconds for the processes (the uninstaller, `odea attendre`,
// a hook shim) to exit.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"

	"odea/connector/internal/machine"
)

func eraseLater(folder string) (string, error) {
	cmd := os.Getenv("ComSpec")
	if cmd == "" {
		cmd = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	}
	c := exec.Command(cmd)
	c.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       machine.DeferredErasureLine(cmd, folder),
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP,
	}
	if err := c.Start(); err != nil {
		return "", err
	}
	_ = c.Process.Release()
	return fmt.Sprintf("%s: deletion deferred by a few seconds (files in use)", folder), nil
}
