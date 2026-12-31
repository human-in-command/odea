// The first turn runs without `--session-id` (dsh refuses an unknown id); its `session` event gives the id later turns resume. Killed before that event, nothing is on disk: the turn is given up, and a fresh session is never started without the brief.
// Headless approvals fail closed, so `odea/session.permission.answer` is declared absent; `workspace-write` (landlock) still lets `odea` run from inside a turn. A Node too old makes dsh stop silently (no output, exit 0): the launch is refused when `dsh --version` prints nothing.
// `--json` writes NDJSON run events on stdout (diagnostics on stderr); the exit code is 0 when the task completed, 1 on error. dsh writes no request counter: requests are counted from its status events.
package dsh

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
)

const (
	// Tool: the agent_type (the server's `dsh` sheet).
	Tool  = "dsh"
	Label = "DeepSeek Harness"
)

var (
	VersionRe = regexp.MustCompile(`^[0-9][0-9A-Za-z._+~-]{0,39}$`)
	KeyRe     = regexp.MustCompile(`^dsh-[0-9]+-[0-9]+$`)
	// The shape of the id dsh's first `session` event carries (`session-<uuid>`).
	SessionIDRe = regexp.MustCompile(`^session-[0-9A-Za-z._-]{8,64}$`)
)

// Variables that must not leak from the connector into a turn: Odea's and other tools'
// markers, and stale dsh markers (the adapter sets its own DSH_HOME and telemetry).
var discardedEnv = []string{
	"CLAUDECODE", "CLAUDE_CODE_", "CLAUDE_ENV_FILE", "ODEA_SESSION_", "ODEA_OFF",
	"ODEA_REPO", "ODEA_ROLE", "ODEA_VIBE_", "PI_CODING_AGENT", "PI_SESSION_", "AI_AGENT",
	"DSH_",
}

// Version managers are covered by machine.FindExecutable, not listed here.
func agentCandidates(goos, home string) []string {
	if home == "" {
		return nil
	}
	if goos == "windows" {
		return []string{filepath.Join(home, ".local", "bin", "dsh.exe"),
			filepath.Join(home, "AppData", "Roaming", "npm", "dsh.cmd")}
	}
	return []string{filepath.Join(home, ".local", "bin", "dsh")}
}

func (*Agent) Gaps() []contract.Gap {
	return []contract.Gap{
		{
			When:        contract.GapLaunched,
			Instruction: "your first message arrives as a user prompt; interactive question tools are disabled",
			Reading: "it comes from Odea, not from a human in front of the screen: " +
				"reach the human with `odea ask`, a thread with `odea write`, then end your turn with \"Done.\"",
		},
	}
}

func (a *Agent) OnPlanExhausted(fn func(provider, window string, resumed time.Time, detail string)) {
	a.Mu.Lock()
	a.OnPlan = fn
	a.Mu.Unlock()
}

func (a *Agent) OnScopedPlanExhausted(fn func(contract.OutOfCreditEvent)) {
	a.Mu.Lock()
	a.OnScopedPlan = fn
	a.Mu.Unlock()
}

func NextUTCMidnight(now time.Time) time.Time { return turnspine.NextUTCMidnight(now) }

// On a Node too old for dsh the command prints nothing and exits 0: the launch guard
// refuses on the empty result.
func parseVersion(out string) string {
	for _, f := range strings.Fields(out) {
		if VersionRe.MatchString(f) {
			return f
		}
	}
	return ""
}

func versionOf(binary string, env []string) string {
	cmd, end := machine.CommandWithTimeout(30*time.Second, binary, "--version")
	defer end()
	cmd.Env = env
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return parseVersion(string(out))
}

func nodeVersion(env []string) string {
	node := machine.FindExecutable("node")
	if node == "" {
		return ""
	}
	cmd, end := machine.CommandWithTimeout(10*time.Second, node, "--version")
	defer end()
	cmd.Env = env
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// dsh's engines field asks for >= 24.22.3, but it runs on >= 22 (verified); below 22
// it stops silently.
func nodeTooOld(version string) bool {
	v := strings.TrimPrefix(strings.TrimSpace(version), "v")
	major, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(major)
	return err != nil || n < 22
}

func hideWindow(c *exec.Cmd) { turnspine.HideWindow(c) }
