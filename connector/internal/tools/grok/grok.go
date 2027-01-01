// Privacy: every turn runs with `--always-approve` and `--no-subagents`; `config.toml` must lock down telemetry, trace upload, auto-update, workspace teleport and error reporting (read-only check), and the matching environment variables are forced while external OTEL and config overlays are stripped.
// Guard rails: only in an approved project (git repository or plain folder), never in the home directory or a filesystem root, never outside a root confirmed in Odea, never in a repository not approved there.
package grok

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
)

// Tool: the agent_type (matches the server's `grok` tool sheet).
const Tool = "grok"

const Provider = "xai"

var (
	VersionRe = regexp.MustCompile(`^[0-9][0-9A-Za-z._+~-]{0,39}$`)
	SessionRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	KeyRe     = regexp.MustCompile(`^(grok-[0-9]+-[0-9]+|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
)

// Variables that must not leak into a turn: another Odea identity, another tool's session,
// external telemetry, trace upload endpoints and inline config overlays that could bypass config.toml.
var discardedEnv = []string{"CLAUDECODE", "CLAUDE_CODE_", "CLAUDE_ENV_FILE", "ODEA_SESSION_", "ODEA_OFF",
	"ODEA_REPO", "ODEA_ROLE", "ODEA_GROK_", "GROK_EXTERNAL_OTEL", "GROK_INTERNAL_OTLP_",
	"GROK_TRACE_UPLOAD_", "GROK_CONFIG"}

// Privacy overrides verified in the `grok` binary, forced on every turn so telemetry, uploads,
// error reporting, auto-updates and subagents stay off.
var hardenedEnv = [][2]string{
	{"GROK_TELEMETRY_ENABLED", "0"},
	{"DISABLE_TELEMETRY", "1"},
	{"GROK_TELEMETRY_TRACE_UPLOAD", "0"},
	{"GROK_TELEMETRY_MIXPANEL_ENABLED", "0"},
	{"GROK_DISABLE_AUTOUPDATER", "1"},
	{"GROK_AUTO_UPDATE", "0"},
	{"GROK_ERROR_REPORTING", "0"},
	{"GROK_SUBAGENTS", "0"},
	{"GROK_WORKSPACE_DATA_COLLECTION_DISABLED", "1"},
	{"GROK_WORKSPACE_UPLOAD_QUEUE_ENABLED", "0"},
}

// `~/.grok/` is checked first: manual installs keep `grok` there rather than in PATH.
func agentCandidates(goos, home string) []string {
	if home == "" {
		return nil
	}
	if goos == "windows" {
		return []string{
			filepath.Join(home, ".grok", "bin", "grok.exe"),
			filepath.Join(home, ".grok", "grok.exe"),
			filepath.Join(home, ".local", "bin", "grok.exe"),
			filepath.Join(home, ".cargo", "bin", "grok.exe"),
		}
	}
	return []string{
		filepath.Join(home, ".grok", "bin", "grok"),
		filepath.Join(home, ".grok", "grok"),
		filepath.Join(home, ".local", "bin", "grok"),
		filepath.Join(home, ".cargo", "bin", "grok"),
	}
}

func (*Agent) Providers() []string { return []string{Provider} }

func (*Agent) Gaps() []contract.Gap {
	return []contract.Gap{
		{When: contract.GapLaunched,
			Instruction: "your first message arrives as a user message; no human watches the terminal",
			Reading: "it comes from Odea, not from a human in front of the screen: " +
				"reach the human with `odea ask`, a thread with `odea write`, then end your turn with \"Done.\""},
	}
}

func (a *Agent) OnPlanExhausted(fn func(provider, window string, resumed time.Time, detail string)) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.OnPlan = fn
}

func newSessionUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		now := uint64(time.Now().UnixNano())
		for i := 0; i < 8; i++ {
			b[i] = byte(now >> (8 * i))
			b[8+i] = byte(now >> (8 * (7 - i)))
		}
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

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

// Extracts the version from `grok --version` output (e.g. "grok 0.2.93", "grok-build v0.2.93",
// or "0.2.93").
func ParseVersion(output string) string {
	firstLine, _, _ := strings.Cut(strings.TrimSpace(output), "\n")
	for _, tok := range strings.Fields(firstLine) {
		cand := strings.TrimPrefix(tok, "v")
		if VersionRe.MatchString(cand) {
			return cand
		}
	}
	return ""
}

func versionOf(binary string) string {
	cmd, end := machine.CommandWithTimeout(20*time.Second, binary, "--version")
	defer end()
	turnspine.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return ParseVersion(string(out))
}
