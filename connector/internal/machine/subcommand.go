package machine

// fin must be deferred: it releases the context's timer when the timeout was not used.

import (
	"context"
	"os/exec"
	"time"
)

func CommandWithTimeout(timeout time.Duration, name string, args ...string) (cmd *exec.Cmd, end func()) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	return exec.CommandContext(ctx, name, args...), cancel
}
