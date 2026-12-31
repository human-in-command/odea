package opencode

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
)

// The agent_type; it must match the server's `opencode` sheet.
const Tool = "opencode"

var (
	VersionRe = regexp.MustCompile(`^[0-9][0-9A-Za-z._+~-]{0,39}$`)
	SessionRe = regexp.MustCompile(`^ses_[A-Za-z0-9]{8,60}$`)
	KeyRe     = regexp.MustCompile(`^(opencode-[0-9]+-[0-9]+|ses_[A-Za-z0-9]{8,60})$`)
)

// Not passed to a turn: another Odea identity, another tool's session, our own
// variables.
var discardedEnv = []string{"CLAUDECODE", "CLAUDE_CODE_", "CLAUDE_ENV_FILE", "ODEA_SESSION_", "ODEA_OFF",
	"ODEA_REPO", "ODEA_ROLE", "ODEA_OPENCODE_", "OPENCODE_SERVER_"}

// Where OpenCode is installed in user space: `~/.local/bin/opencode`, and
// `~/.opencode/bin/opencode` for the official script.
func agentCandidates(goos, home string) []string {
	if home == "" {
		return nil
	}
	if goos == "windows" {
		return []string{filepath.Join(home, ".opencode", "bin", "opencode.exe")}
	}
	return []string{filepath.Join(home, ".local", "bin", "opencode"), filepath.Join(home, ".opencode", "bin", "opencode")}
}

// Welcome sheet, rules and brief reach OpenCode as a user's message; nobody reads
// its screen, and its `question` tool waits for an answer nobody gives.
func (*Agent) Gaps() []contract.Gap {
	return []contract.Gap{
		{When: contract.GapLaunched,
			Instruction: "your first message arrives as a user message; `question` tool",
			Reading: "it comes from Odea, not from a human in front of the screen: nobody reads `question`; " +
				"reach the human with `odea ask`, a thread with `odea write`, then end your turn with \"Done.\""},
	}
}

func (a *Agent) OnPlanExhausted(fn func(provider, window string, resumed time.Time, detail string)) {
	a.Mu.Lock()
	a.OnPlan = fn
	a.Mu.Unlock()
}

func quotaReport(c *conversation, rateLimited bool, errMessage string, now time.Time) (provider, window string, resumed time.Time, detail string, ok bool) {
	if !rateLimited {
		return "", "", time.Time{}, "", false
	}
	s := strings.ToLower(errMessage)
	isAPI := c != nil && c.SpineAccess().HoldsAPIKey()
	if isBusyModel(s) || (!planExhausted(s) && !isAPI) {
		return "", "", time.Time{}, "", false
	}
	switch {
	case contract.HasFailureSign(Tool, contract.MarkWindowDay, s):
		window, resumed = "day", NextUTCMidnight(now)
	case contract.HasFailureSign(Tool, contract.MarkWindowCycle, s):
		window = "cycle"
	default:
		window = "5h"
	}
	provider = FreeProvider
	if c != nil {
		if p := strings.TrimSpace(c.SpineProvider()); p != "" {
			provider = p
		} else if p, _, hasSlash := strings.Cut(strings.TrimSpace(c.Model), "/"); hasSlash && p != "" {
			provider = p
		}
	}
	detail = turnspine.Summary(errMessage, "429")
	if len(detail) > 120 {
		detail = detail[:120]
	}
	return provider, window, resumed, detail, true
}

// OpenRouter's daily free quota comes back at UTC midnight.
func NextUTCMidnight(now time.Time) time.Time { return turnspine.NextUTCMidnight(now) }

type versionCache struct {
	binary  string
	modTime time.Time
	readOne time.Time
	version string
}

func (v *versionCache) read(binary string, read func() string) string {
	st, err := os.Stat(binary)
	if err != nil {
		return ""
	}
	if v.binary == binary && v.modTime.Equal(st.ModTime()) && time.Since(v.readOne) < time.Hour {
		return v.version
	}
	v.binary, v.modTime, v.readOne, v.version = binary, st.ModTime(), time.Now(), read()
	return v.version
}

func versionOf(binary string) string {
	cmd, end := machine.CommandWithTimeout(20*time.Second, binary, "--version")
	defer end()
	turnspine.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return versionIn(string(out))
}

// The CLI may print `opencode v2.6.3`: a leading `v` is tolerated.
func versionIn(output string) string {
	for _, w := range strings.Fields(output) {
		if w = strings.TrimPrefix(w, "v"); VersionRe.MatchString(w) {
			return w
		}
	}
	return ""
}
