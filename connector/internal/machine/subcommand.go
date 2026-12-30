package machine

// CommandWithTimeout: the common utility for a time-bounded subprocess. The
// timeout cancels the context: the process is killed as with any exceeded
// `exec.CommandContext`; stdin, stdout, `Dir`, `Env` stay the caller's
// choice. `fin`: to be `defer`red, releases the context without waiting for
// the timeout if it was not used.

import (
	"context"
	"os/exec"
	"time"
)

func CommandWithTimeout(timeout time.Duration, name string, args ...string) (cmd *exec.Cmd, end func()) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	return exec.CommandContext(ctx, name, args...), cancel
}
