//go:build windows

package mcpconf

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

func helperCommand(ctx context.Context, helper string) *exec.Cmd {
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	cmd := exec.CommandContext(ctx, comspec)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: windowsHelperCmdLine(comspec, helper)}
	return cmd
}
