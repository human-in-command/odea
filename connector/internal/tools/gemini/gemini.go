package gemini

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

const Tool = "gemini"

// Neon is the equivalent of Sonnet in the middle of the Gemini 4 range; Argon, an outdated initial version, is removed.
const DefaultModel = "gemini-4-neon-medium"

var (
	VersionRe      = regexp.MustCompile(`^[0-9][0-9A-Za-z._+~-]{0,39}$`)
	ConversationRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{7,63}$`)
)

// ConversationsFolder: where agy stores a conversation (`<id>.db`, measured).
func ConversationsFolder(home string) string {
	return filepath.Join(home, ".gemini", "antigravity-cli", "conversations")
}

// agy resumes `--conversation <id>`, or, if it no longer knows it, opens a new one with only a warning (measured).
// The identifier it returns is authoritative: the new one is attached, and the context loss goes to the log.
func (a *Agent) linkAfterResume(c *conversation, resumed, conv string) {
	if conv == "" || conv == resumed {
		return
	}
	a.journal("conversation %s: agy no longer knew %s and opened a new one (%s), without prior context",
		c.Key, resumed, conv)
	a.attach(c, conv, "new conversation opened by agy on resume")
}

// agy receives the welcome sheet, rules and brief as a user's query, and nobody reads its screen.
// The session runs held in `agy acp`: its `run_command` background tasks survive between turns without blocking reception.
func (*Agent) Gaps() []contract.Gap {
	return []contract.Gap{
		{When: contract.GapLaunched,
			Instruction: "your first message arrives as a user request",
			Reading: "it comes from Odea, not from a human in front of the screen: reach the human with `odea ask`, " +
				"a thread with `odea write`, then end your turn with \"Done.\""},
		{When: contract.GapAlways,
			Instruction: "the `schedule` tool (agy's internal timer or cron) to remind yourself later",
			Reading: "prefer `odea wake`, persisted by Odea (survives a restart or handoff); " +
				"your `run_command` background tasks survive between turns without blocking your session, end your turn with \"Done.\" after `odea write`"},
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
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	if l := strings.Fields(string(out)); len(l) > 0 && VersionRe.MatchString(l[0]) {
		return l[0]
	}
	return ""
}

func summary(s, fallback string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return fallback
	}
	if r := []rune(s); len(r) > 160 {
		return string(r[:160]) + "…"
	}
	return s
}

var reAnsi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)?`)

const frame = "│┃║|╭╮╰╯┌┐└┘╔╗╚╝─━═ \t"

func endErrors(s string) string {
	var useful []string
	for _, l := range strings.Split(reAnsi.ReplaceAllString(s, ""), "\n") {
		l = strings.Trim(strings.TrimSpace(l), frame)
		if strings.IndexFunc(l, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0 {
			useful = append(useful, summary(l, ""))
		}
	}
	switch len(useful) {
	case 0:
		return ""
	case 1:
		return useful[0]
	}
	return useful[0] + " … " + useful[len(useful)-1]
}

func exitCode(err error) string {
	var ee *exec.ExitError
	switch {
	case err == nil:
		return "code 0"
	case errors.As(err, &ee) && ee.ExitCode() >= 0:
		return fmt.Sprintf("code %d", ee.ExitCode())
	}
	return err.Error()
}

func withErrors(err error, errs string) error {
	if f := endErrors(errs); f != "" {
		return fmt.Errorf("%v; stderr: %s", err, f)
	}
	return err
}
