//go:build !windows

package mcpconf

import (
	"context"
	"os/exec"
)

func helperCommand(ctx context.Context, helper string) *exec.Cmd {
	return exec.CommandContext(ctx, "bash", "-c", helper)
}
