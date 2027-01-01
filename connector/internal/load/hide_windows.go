package load

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Windows opens a console window for a child process: this keeps it from flashing on screen.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
