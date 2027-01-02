package machine

// fin must be deferred: it releases the context's timer when the timeout was not used.

import (
	"context"
	"os"
	"os/exec"
	"time"

	"odea/connector/internal/serverenv"
)

func CommandWithTimeout(timeout time.Duration, name string, args ...string) (cmd *exec.Cmd, end func()) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	cmd = exec.CommandContext(ctx, name, args...)
	cmd.Env = serverenv.StripSecrets(os.Environ())
	return cmd, cancel
}
