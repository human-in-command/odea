package claude

import (
	"slices"
	"strings"
	"time"

	"odea/connector/internal/contract"
)

// Defaults to bypassPermissions: the wake-up must be able to act (like ZCode's yolo).
func (c *Claude) resumeMode(mode string) string {
	switch mode {
	case "bypass":
		return "bypassPermissions"
	case "prompting":
		return "default"
	}
	configured := ""
	if c.conf != nil {
		configured = c.conf.Permission
	}
	switch {
	case configured == "":
		return "bypassPermissions"
	case slices.Contains(Permissions, configured):
		return configured
	}
	c.journal("unrecognized tools.claude-code.permission %q: resuming in \"default\" (accepted: %s)",
		configured, strings.Join(Permissions, ", "))
	return "default"
}

// The first re-declaration brings the conversation into the table (dead, it can be woken); a known one only
// changes if its directory was missing.
func (c *Claude) linkUp(key string, sig contract.Signal) {
	if key == "" {
		return
	}
	c.lmu.Lock()
	defer c.lmu.Unlock()
	attested := attestable(sig.Mode)
	if r := c.byKey(key); r != nil {
		if r.Folder == "" && sig.Cwd != "" {
			r.Folder = sig.Cwd
			c.persist()
		}
		if attested {
			// A signal that attests the mode makes it a fact (the resume default is not
			// one) — and the freshest wins (a resume may change the mode of the spawn).
			r.Mode, r.SeenMode = c.resumeMode(sig.Mode), true
			c.persist()
		}
		return
	}
	bin := c.Binary()
	if bin == "" {
		bin = "claude"
	}
	r := &launchedConversation{Job: newJob(), Key: key, Folder: sig.Cwd, Binary: bin,
		Mode: c.resumeMode(sig.Mode), SeenMode: attested, Role: sig.Role, LaunchedAt: float64(time.Now().Unix())}
	c.launchedList[r.Job] = r
	c.persist()
	c.journal("conversation %s linked to connector (%s): wakeable via claude --resume", key, r.Job)
}

// Lmu not held.
func (c *Claude) processOf(key string) map[int]string {
	out := map[int]string{}
	if key == "" || !c.hasPrimitive() {
		return out
	}
	for _, e := range c.Registry() {
		if rawStr(e.SessionID) != key {
			continue
		}
		if pid, ok := pidOf(e.PID); ok {
			out[pid] = RegistryStart(e)
		}
	}
	return out
}

// A resume of a conversation ended by Odea (or a wake-up started just before the end) can declare itself under a
// new session: a live process on this key, not one Odea was stopping, erases the end mark. Lmu not held.
func (c *Claude) reopenIfResumed(key string, pid int) {
	if key == "" || pid <= 1 {
		return
	}
	start, err := c.machine.ProcessStart(pid)
	if err != nil || start == "" {
		return
	}
	c.lmu.Lock()
	defer c.lmu.Unlock()
	r := c.byKey(key)
	if r == nil || !r.Terminated {
		return
	}
	if d, ok := r.endPIDs[pid]; ok && (d == "" || d == start) {
		return
	}
	r.Terminated, r.endPIDs = false, nil
	r.bgFailures, r.printFallback = 0, false
	r.succeed()
	c.persist()
	c.journal("conversation %s resumed (process %d) after Odea termination: wakeable again via claude --resume", key, pid)
}

// Dead, it is woken by the connector (Deliverer.Request then calls it "listening").
func (c *Claude) WokenByConnector(key string) bool {
	c.lmu.Lock()
	defer c.lmu.Unlock()
	r := c.byKey(key)
	return r != nil && !r.Terminated
}
