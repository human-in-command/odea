// `claude --bg` hands the session to the daemon's spare process, which inherits the DAEMON's environment, not the spawn's (measured on CLI 2.1.295): no role in the environment of a --bg (BgLaunchEnv).
// The role comes from `claude-lancees.json`, matched by session key; if the hook shim speaks before the spawn knows its key, the role is set on attachment.
// At SessionStart the job is not in the table yet (~2 s after the hook): `CLAUDE_JOB_DIR` and the state name (`agora-<action>-<role>`) carry the action number.
package claude

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

// Size cap on a job's state.json: it carries the spawn prompt (a few KB usually).
const maxJobState = 64 * 1024

var launchNameRe = regexp.MustCompile(`^(?:odea|agora)-(\d+)(-|$)`)

// Without any ODEA_ROLE: neither the spawn's, nor one inherited from the connector or its configuration.
func BgLaunchEnv(base []string, extra map[string]string) []string {
	without := make(map[string]string, len(extra))
	for k, v := range extra {
		if k != "ODEA_ROLE" {
			without[k] = v
		}
	}
	return machine.LaunchEnv(base, append(append([]string(nil), discardedEnv...), "ODEA_ROLE"), without, "")
}

// Only these two levels count: a `claude` started from the shell of a background session has its own environment.
func ServedByDaemon(session, parent []string) bool {
	if subcommand(session) == "bg-spare" {
		return true
	}
	switch subcommand(parent) {
	case "bg-pty-host", "bg-spare":
		return true
	case "daemon":
		return len(parent) > 2 && parent[2] == "run"
	}
	return false
}

// The daemon's spare and terminal host rewrite their title (measured on CLI 2.1.295): the first word is
// `claude bg-spare` or `claude bg-pty-host`.
func subcommand(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	if f := strings.Fields(argv[0]); len(f) == 2 && f[0] == "claude" {
		return f[1]
	}
	if len(argv) < 2 || strings.TrimSuffix(filepath.Base(argv[0]), ".exe") != "claude" {
		return ""
	}
	return argv[1]
}

// For a session served by the daemon, the ODEA_ROLE it inherits is the daemon's: not used.
func SessionRole(signalRole, launchRole string, daemon bool) string {
	switch {
	case launchRole != "":
		return launchRole
	case daemon:
		return ""
	}
	return signalRole
}

func (c *Claude) FixSignal(sig contract.Signal) contract.Signal {
	launchRole, launchRepo, launched := "", "", false
	c.lmu.Lock()
	// Only a conversation spawned by Odea (a `--bg` job) has a spawn role; a linked one takes the ODEA_ROLE read
	// at link time: the signal of the moment is as good.
	if r := c.byKey(sig.Key); r != nil && jobRe.MatchString(r.Job) {
		launchRole, launchRepo, launched = r.Role, r.Repository, true
	}
	c.lmu.Unlock()
	if !launched && sig.Action == 0 && sig.Job != "" && sig.Source == "startup" {
		sig.Action = c.birth(sig)
	}
	daemon := c.servedByDaemon(sig)
	sig.Role = SessionRole(sig.Role, launchRole, daemon)
	sig.Repository = SessionRepository(sig.Repository, launchRepo, launched, daemon)
	return sig
}

// 0: unknown, Odea will attach it when the action returns.
func (c *Claude) birth(sig contract.Signal) int64 {
	n, reason := JobAction(c.root, sig.Job, sig.Key)
	if n > 0 {
		c.journal("spawn: action %d (CLAUDE_JOB_DIR, job %s)", n, sig.Job)
	} else {
		c.journal("unknown spawn origin at startup (%s)", reason)
	}
	return n
}

// A `CLAUDE_JOB_DIR` inherited from elsewhere does not designate this conversation: the job must match the
// prefix of the session key.
func JobAction(root, job, key string) (int64, string) {
	if !jobRe.MatchString(job) {
		return 0, "unreadable job \"" + job + "\""
	}
	if !strings.HasPrefix(key, job) {
		return 0, "job " + job + " outside session key"
	}
	f, err := os.Open(filepath.Join(root, "jobs", job, "state.json"))
	if err != nil {
		return 0, "no state.json for job " + job
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxJobState+1))
	if err != nil || len(b) > maxJobState {
		return 0, "state.json for job " + job + " unreadable or too large"
	}
	var st struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(b, &st) != nil {
		return 0, "state.json for job " + job + " unreadable"
	}
	if st.Name == "" {
		return 0, "state.json of job " + job + " has no name"
	}
	m := launchNameRe.FindStringSubmatch(st.Name)
	if m == nil {
		return 0, "name \"" + st.Name + "\" is not a spawn name"
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n <= 0 {
		return 0, "name \"" + st.Name + "\" is not a spawn name"
	}
	return n, ""
}

// The ODEA_REPO of a daemon session is the daemon's, so it is ignored: a daemon
// session absent from the table is treated like a spawn by directory, where the
// project of the directory decides. A terminal session keeps its signal.
func SessionRepository(signalRepo, launchRepo string, launched, daemon bool) string {
	switch {
	case !launched && !daemon:
		return signalRepo
	case launchRepo != "":
		return launchRepo
	case !daemon && signalRepo != "":
		return signalRepo
	}
	return ""
}

func (c *Claude) servedByDaemon(sig contract.Signal) bool {
	if !sig.WithPID || sig.PID <= 1 || c.machine == nil {
		return false
	}
	session, err := c.machine.CommandLine(sig.PID)
	if err != nil {
		return false
	}
	var parent []string
	if p, err := c.machine.Parent(sig.PID); err == nil && p > 1 {
		parent, _ = c.machine.CommandLine(p)
	}
	return ServedByDaemon(session, parent)
}
