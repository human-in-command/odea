package cursor

// Windows: the CLI is a `cursor-agent.cmd` resolved each time, never `versions\\<v>\\…` (the update changes it). A turn's text never goes through `cmd.exe`: a fixed powershell call reads it from an environment variable, and its straight quotes become typographic ones (powershell 5.1 cuts them before `node`).
// Each turn carries `--force` and `--approve-mcps`; `--trust` only comes from the connector.

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

type Turn struct {
	Invite     string
	Folder     string
	Resumption string
	Args       []string
	Trust      bool
	Model      string
}

var forbiddenOptions = []string{"--trust"}

// Finding them, or their aliases, in the configuration does not pass them a second time.
var placedOptions = []string{"--approve-mcps", "--yolo", "--force", "-f"}

func forbiddenOption(args []string) string {
	for _, a := range args {
		name, _, _ := strings.Cut(a, "=")
		for _, x := range forbiddenOptions {
			if name == x {
				return a
			}
		}
	}
	return ""
}

// Never a leading `-`: the CLI would read it as an option. Neither a straight quote nor a trailing backslash
// on Windows. It cuts nothing: the limit is enforced in prompt.go.
func cleanPrompt(text, goos string) string {
	t := strings.ReplaceAll(text, "\x00", "")
	if strings.TrimSpace(t) == "" {
		t = "Session opened from Odea."
	}
	if strings.HasPrefix(strings.TrimSpace(t), "-") {
		t = "Consigne : " + t
	}
	if goos == "windows" {
		t = strings.ReplaceAll(t, `"`, "”")
		if strings.HasSuffix(t, `\`) {
			t += " "
		}
	}
	return t
}

func argsWithoutBypass(args []string) []string {
	var out []string
	for n := 0; n < len(args); n++ {
		a := args[n]
		name, _, equal := strings.Cut(a, "=")
		if slices.Contains(placedOptions, name) {
			continue
		}
		if name == "--mode" {
			if !equal {
				n++
			}
			continue
		}
		out = append(out, a)
	}
	return out
}

// turnArgs: the CLI arguments, in the measured order.
func turnArgs(t Turn, goos string) []string {
	a := []string{"-p", cleanPrompt(t.Invite, goos), "--output-format", "json", "--workspace", t.Folder,
		"--force", "--approve-mcps"}
	if t.Trust {
		a = append(a, "--trust")
	}
	if t.Resumption != "" {
		a = append(a, "--resume", t.Resumption)
	}
	if t.Model != "" {
		a = append(a, "--model", t.Model)
	}
	return append(a, argsWithoutBypass(t.Args)...)
}

func AgentCommand(goos, bin string, t Turn) ([]string, [][2]string, error) {
	if x := forbiddenOption(t.Args); x != "" {
		return nil, nil, fmt.Errorf("option %s refused in tools.cursor-agent.args "+
			"(--trust comes only from confirmed roots in Odea)", x)
	}
	if t.Model != "" && !modelRe.MatchString(t.Model) {
		return nil, nil, fmt.Errorf("unreadable model %q for cursor-agent", t.Model)
	}
	if n, max := promptSize(t.Invite, goos), maxPrompt(goos); n > max {
		return nil, nil, fmt.Errorf("prompt of %d %s exceeds limit of %d (%s): never truncated silently",
			n, promptUnit(goos), max, goos)
	}
	args := turnArgs(t, goos)
	if goos != "windows" {
		return append([]string{bin}, args...), nil, nil
	}
	ext := bin[len(bin)-len(extension(bin)):]
	if !strings.EqualFold(ext, ".cmd") {
		return nil, nil, fmt.Errorf("cursor-agent expected as .cmd on Windows (%s)", bin)
	}
	env := [][2]string{{"ODEA_CURSOR_PS1", bin[:len(bin)-len(ext)] + ".ps1"}}
	call := []string{"&", "$env:ODEA_CURSOR_PS1"}
	for n, a := range args {
		k := "ODEA_CURSOR_A" + strconv.Itoa(n)
		env = append(env, [2]string{k, a})
		call = append(call, "$env:"+k)
	}
	argv := []string{"powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-Command", strings.Join(call, " ") + "; exit $LASTEXITCODE"}
	return argv, env, nil
}

func extension(p string) string {
	b := anyBase(p)
	if i := strings.LastIndexByte(b, '.'); i > 0 {
		return b[i:]
	}
	return ""
}

// No result event in the output: the cause, when there is one, is on stderr.
var ErrNoJSONResult = errors.New("no JSON result")

func readResult(output string) (key, text string, err error) {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for n := len(lines) - 1; n >= 0; n-- {
		l := strings.TrimSpace(lines[n])
		if !strings.HasPrefix(l, "{") {
			continue
		}
		var r struct {
			Type      string `json:"type"`
			Subtype   string `json:"subtype"`
			IsError   bool   `json:"is_error"`
			Result    any    `json:"result"`
			SessionID string `json:"session_id"`
		}
		if json.Unmarshal([]byte(l), &r) != nil || r.Type != "result" {
			continue
		}
		text = strings.TrimSpace(fmt.Sprint(r.Result))
		if r.Result == nil {
			text = ""
		}
		if r.Subtype != "success" || r.IsError {
			return "", text, fmt.Errorf("%s", turnspine.Summary(text, r.Subtype))
		}
		if !ConversationRe.MatchString(r.SessionID) {
			return "", text, fmt.Errorf("unreadable session_id in result")
		}
		return r.SessionID, text, nil
	}
	return "", "", fmt.Errorf("%w (%s)", ErrNoJSONResult, turnspine.Summary(output, "empty output"))
}

// The stderr of an unknown model ends with the list of available models: keep the sentence only,
// the list fills the whole message.
func trimModelList(errs string) string {
	if !contract.HasFailureSign(AgentTool, contract.MarkModelGone, errs) {
		return errs
	}
	lines := strings.Split(errs, "\n")
	for i, l := range lines {
		if j := strings.Index(l, "Available models:"); j >= 0 {
			lines[i] = strings.TrimSpace(l[:j])
		}
	}
	return strings.Join(lines, "\n")
}

func OutOfCreditSign(s string) bool {
	return contract.HasFailureSign(AgentTool, contract.MarkRefusal, s)
}
