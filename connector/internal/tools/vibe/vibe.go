package vibe

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

const (
	// Tool: the agent_type (the server's `vibe` sheet).
	Tool     = "vibe"
	Provider = "mistral"
)

var (
	// VersionRe: a version token from `vibe --version` (`vibe 2.22.0`, `vibe 3.1.5`).
	VersionRe = regexp.MustCompile(`^[0-9][0-9A-Za-z._+~-]{0,39}$`)
	SessionRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	KeyRe     = regexp.MustCompile(`^(vibe-[0-9]+-[0-9]+|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
)

var discardedEnv = []string{
	"CLAUDECODE", "CLAUDE_CODE_", "CLAUDE_ENV_FILE", "ODEA_SESSION_", "ODEA_OFF",
	"ODEA_REPO", "ODEA_ROLE", "ODEA_VIBE_",
}

// agentCandidates: standard user-space install locations of `vibe` (uv tool).
func agentCandidates(goos, home string) []string {
	if home == "" {
		return nil
	}
	if goos == "windows" {
		return []string{filepath.Join(home, ".local", "bin", "vibe.exe")}
	}
	return []string{filepath.Join(home, ".local", "bin", "vibe")}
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
	a.mu.Lock()
	a.onPlan = fn
	a.mu.Unlock()
}

func (a *Agent) reportRateLimit(conv *conversation, r Result) {
	window, resumed, ok := r.QuotaWindow(time.Now())
	if !ok {
		return
	}
	a.mu.Lock()
	cb, scoped, sessionID, managed := a.onPlan, a.onScopedPlan, conv.SID, conv.Managed
	a.mu.Unlock()
	if cb == nil && scoped == nil {
		return
	}
	detail := summary(r.ErrMessage, "429")
	if len(detail) > 120 {
		detail = detail[:120]
	}
	if scoped == nil {
		cb(Provider, window, resumed, detail)
		return
	}
	event := contract.OutOfCreditEvent{Provider: Provider, Window: window, ResumesAt: resumed, Detail: detail}
	if managed != nil {
		event.ToolAccountID, event.Tool, event.SessionID = managed.ToolAccountID, Tool, sessionID
	}
	scoped(event)
}

func NextUTCMidnight(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
}

// Optional flags of the installed vibe CLI, detected from `vibe --help`: 3.x ships --output-dir, --model and --thinking; 2.22.x does not.
type cliCaps struct {
	OutputDir    bool
	ModelFlag    bool
	ThinkingFlag bool
}

// Handles `vibe 3.1.5` and a bare `3.1.5`.
func parseVersion(out string) string {
	for _, f := range strings.Fields(out) {
		if VersionRe.MatchString(f) {
			return f
		}
	}
	return ""
}

func parseHelpCaps(out string) cliCaps {
	return cliCaps{
		OutputDir:    strings.Contains(out, "--output-dir"),
		ModelFlag:    strings.Contains(out, "--model"),
		ThinkingFlag: strings.Contains(out, "--thinking"),
	}
}

func firstFile(candidates []string) string {
	for _, c := range candidates {
		if c != "" && machine.IsRegularFile(c) {
			return c
		}
	}
	return ""
}

// versionCache: cached CLI version and help capabilities, refreshed if the
// binary stamp changes or after one hour.
type versionCache struct {
	stamp   machine.BinaryStamp
	hasBin  bool
	readOne time.Time
	version string
	caps    cliCaps
	hasCaps bool
}

func (v *versionCache) read(binary string, readVer func() string, readCaps func() cliCaps) (string, cliCaps) {
	stamp, ok := machine.StampBinary(binary)
	if !ok {
		*v = versionCache{}
		return "", cliCaps{}
	}
	if v.hasBin && v.stamp.Equal(stamp) && time.Since(v.readOne) < machine.VersionCacheTTL && v.hasCaps {
		return v.version, v.caps
	}
	ver := readVer()
	caps := cliCaps{}
	if readCaps != nil {
		caps = readCaps()
	}
	v.stamp, v.hasBin, v.readOne, v.version, v.caps, v.hasCaps = stamp, true, time.Now(), ver, caps, true
	return v.version, v.caps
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

func helpCapsOf(binary string) cliCaps {
	cmd, end := machine.CommandWithTimeout(20*time.Second, binary, "--help")
	defer end()
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return cliCaps{}
	}
	return parseHelpCaps(string(out))
}
