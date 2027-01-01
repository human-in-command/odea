// Pi runs `--no-approve`: project-local `.pi` resources (executable code) never load unattended.
// Pi asks no per-tool approval, so `odea/session.permission.answer` is declared absent.
// `--mode json` exits 0 even when a turn failed: the failure is read in the events (`message_end`, `auto_retry_end`).
package pi

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
)

const (
	Tool  = "pi"
	Label = "Pi"
)

var (
	VersionRe = regexp.MustCompile(`^[0-9][0-9A-Za-z._+~-]{0,39}$`)
	// The key is also Pi's `--session-id`, which accepts letters, digits, `.`, `_` and `-`.
	KeyRe = regexp.MustCompile(`^pi-[0-9]+-[0-9]+$`)
)

// Pi sets fresh PI_SESSION_* for its children: stale ones must not leak into a turn.
var discardedEnv = []string{
	"CLAUDECODE", "CLAUDE_CODE_", "CLAUDE_ENV_FILE", "ODEA_SESSION_", "ODEA_OFF",
	"ODEA_REPO", "ODEA_ROLE", "ODEA_VIBE_", "PI_CODING_AGENT", "PI_SESSION_ID",
	"PI_SESSION_FILE", "PI_PROVIDER", "PI_MODEL", "PI_REASONING_LEVEL", "AI_AGENT",
}

// The pi installer puts the binary in ~/.local/bin; machine.FindExecutable covers npm and version managers.
func agentCandidates(goos, home string) []string {
	if home == "" {
		return nil
	}
	if goos == "windows" {
		return []string{filepath.Join(home, ".local", "bin", "pi.exe"),
			filepath.Join(home, "AppData", "Roaming", "npm", "pi.cmd")}
	}
	return []string{filepath.Join(home, ".local", "bin", "pi")}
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

func NextUTCMidnight(now time.Time) time.Time { return turnspine.NextUTCMidnight(now) }

func parseVersion(out string) string {
	for _, f := range strings.Fields(out) {
		if VersionRe.MatchString(f) {
			return f
		}
	}
	return ""
}

func versionOf(binary string) string {
	cmd, end := machine.CommandWithTimeout(20*time.Second, binary, "--version")
	defer end()
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return parseVersion(string(out))
}

func hideWindow(c *exec.Cmd) { turnspine.HideWindow(c) }
