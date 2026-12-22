package load

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// hideWindow: nothing flashes on screen.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
