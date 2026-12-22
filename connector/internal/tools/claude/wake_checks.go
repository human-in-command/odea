package claude

// The checks a wake-up passes before a new claude process starts (wake.go).

import (
	"os"
	"time"
)

// folderFound: a turn starts in the conversation's working directory; without
// it the wake-up is noted as failed.
func (c *Claude) folderFound(key string, r *launchedConversation, folder string) bool {
	if folder == "" {
		// without a working directory, the turn would not start in the right place
		c.noteWake(r, "unknown working directory for conversation")
		return false
	}
	if st, err := os.Stat(folder); err != nil || !st.IsDir() {
		// A removed worktree — without this check, the failure read "fork/exec
		// …systemd-run: no such file or directory".
		c.noteWake(r, "working directory for conversation not found: "+folder)
		c.TurnFailed(key, false, "working directory of the conversation not found")
		return false
	}
	return true
}

// globalMCPBlocksWake: a new process loads the global MCP servers, so either
// wake-up is audited first. The messages stay waiting until the file or the
// allowlist changes, and the audit is retried with the wake-up backoff: the
// file is large and the delivery watch ticks twice a second.
func (c *Claude) globalMCPBlocksWake(key string, r *launchedConversation) bool {
	c.lmu.Lock()
	env, role := r.Env, r.Role
	c.lmu.Unlock()
	err := c.checkGlobalMCP(LaunchEnv(os.Environ(), env, role))
	if err == nil {
		return false
	}
	c.lmu.Lock()
	r.fail(err.Error())
	r.recordFailurePause(time.Now())
	c.lmu.Unlock()
	c.TurnFailed(key, false, err.Error())
	return true
}
