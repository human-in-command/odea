package claude

// The hook shim reads no token and never calls Odea: it talks to the service through its local socket, which alone declares the session.
// Always exit code 0: a code 2 would block the tool under PreToolUse. An error is one line on standard error.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/machine"
	"odea/connector/internal/shim"
)

type claudeHookInput struct {
	Present        bool            `json:"-"`
	SessionID      flexString      `json:"session_id"`
	Cwd            flexString      `json:"cwd"`
	PermissionMode flexString      `json:"permission_mode"`
	Source         flexString      `json:"source"`
	AgentID        json.RawMessage `json:"agent_id"`
	StopHookActive flexBool        `json:"stop_hook_active"`
	CursorVersion  flexString      `json:"cursor_version"`
	ConversationID flexString      `json:"conversation_id"`
	ToolName       flexString      `json:"tool_name"`
	ToolInput      json.RawMessage `json:"tool_input"`
	RateLimits     json.RawMessage `json:"rate_limits"`
}

func parseClaudeHookInput(stdin []byte) claudeHookInput {
	trimmed := bytes.TrimPrefix(stdin, []byte("\xef\xbb\xbf"))
	var in claudeHookInput
	if !unmarshalObject(trimmed, &in) {
		return claudeHookInput{}
	}
	var fields map[string]json.RawMessage
	if unmarshalObject(trimmed, &fields) && len(fields) > 0 {
		in.Present = true
	}
	return in
}

const (
	startTimeout = 45 * time.Second // declaration, welcome sheet and delivery take-up, service side
)

// The log hint must be specific to each system (a systemctl hint was once shown on all three).
func unavailable(m contract.Machine) string {
	return "Odea unavailable: connector stopped (for the machine owner: " + m.LogHint() + "). " +
		"The session continues without Odea."
}

func (*Claude) Events() []string {
	return []string{"start", "pause", "pre-tool", "permission", "stop", "statusline", "demarrer", "avant-outil"}
}

func (c *Claude) Run(evt string, stdin []byte, environ []string, svc contract.ShimService, output, errs io.Writer) (code int) {
	defer func() {
		if r := recover(); r != nil { // never block: neither the session nor the tool
			_, _ = fmt.Fprintf(errs, "odea shim claude %s : %T : %v\n", evt, r, r)
			code = 0
		}
	}()
	env := shim.EnvMap(environ)
	data := parseClaudeHookInput(stdin)
	if launchedByCursor(data) {
		// Only the start logs: pre-tool runs on every tool.
		if evt == "start" || evt == "demarrer" {
			svc.Log("hook ignored: " + cursorReason)
		}
		return 0
	}
	switch evt {
	case "start", "demarrer":
		return shimStart(data, env, svc, output, c.machine)
	case "pause":
		return 0 // the former PreCompact hook, until the settings are repaired
	case "pre-tool", "avant-outil":
		return shimBeforeTool(data, stdin, output)
	case "permission":
		return c.shimPermission(data, env, svc, output)
	case "stop":
		return shimStop(data, env, svc, output, c.machine)
	case "statusline":
		return c.shimStatusLine(data, svc)
	}
	return 0
}

const cursorReason = "Claude hook launched by Cursor"

// Cursor runs Claude Code's hooks and sends `cursor_version` and `conversation_id` on standard input: fields Claude Code never sends.
// Only standard input decides: CURSOR_VERSION would also be inherited by a real Claude Code started in Cursor's integrated terminal.
func launchedByCursor(data claudeHookInput) bool {
	return strings.TrimSpace(string(data.CursorVersion)) != "" || strings.TrimSpace(string(data.ConversationID)) != ""
}

func ancestorsMode(m contract.Machine) string {
	r, _ := shim.Ancestors(m, os.Getppid(), func(args []string) (string, bool) {
		for _, a := range args {
			if a == "--dangerously-skip-permissions" {
				return "bypassPermissions", true
			}
		}
		for i, a := range args {
			if a == "--permission-mode" && i+1 < len(args) {
				return args[i+1], true
			}
			if strings.HasPrefix(a, "--permission-mode=") {
				return strings.SplitN(a, "=", 2)[1], true
			}
		}
		return "", false
	})
	return r
}

// A bare `claude -p` is a bounded task; stream-driven sessions (`--sdk-url`, `--input-format`) are real conversations.
func nonInteractiveLaunch(env map[string]string, m contract.Machine) bool {
	if m == nil || env["ODEA_DECLARE_PRINT"] == "1" {
		return false
	}
	r, _ := shim.Ancestors(m, os.Getppid(), func(args []string) (string, bool) {
		p := false
		for _, a := range args {
			if a == "-p" || a == "--print" {
				p = true
			}
		}
		if !p {
			return "", false
		}
		for _, a := range args {
			if a == "--sdk-url" || strings.HasPrefix(a, "--sdk-url=") || strings.HasPrefix(a, "--input-format") {
				return "non", true
			}
		}
		return "oui", true
	})
	return r == "oui"
}

func sessionSignal(data claudeHookInput, env map[string]string, m contract.Machine) contract.Signal {
	sig := contract.Signal{Tool: "claude-code", Key: strings.TrimSpace(string(data.SessionID))}
	if pid := env["CLAUDE_PID"]; pid != "" && shim.IsASCIIDigits(pid) {
		var n int
		fmt.Sscan(pid, &n)
		sig.PID, sig.WithPID = n, true
	}
	cwd := string(data.Cwd)
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	sig.Cwd = cwd
	mode := string(data.PermissionMode)
	if mode == "" {
		mode = ancestorsMode(m)
	}
	src := string(data.Source)
	if src == "" {
		src = "startup"
	}
	sig.Source = src
	sig.Mode, sig.Socket, sig.Token = mode, env["CLAUDE_CODE_MESSAGING_SOCKET"], env["CLAUDE_CODE_MESSAGING_TOKEN"]
	sig.Repository = strings.TrimSpace(env["ODEA_REPO"])
	sig.Role = strings.Join(strings.Fields(env["ODEA_ROLE"]), " ")
	sig.Shell = env["SHELL"]
	// A `claude --bg` session has its job in the hook environment (`~/.claude/jobs/<job>`); the hook shim only passes it on.
	if d := strings.TrimSpace(env["CLAUDE_JOB_DIR"]); d != "" {
		sig.Job = filepath.Base(d)
	}
	return sig
}

var (
	envNameRe  = regexp.MustCompile(`^ODEA_[A-Z_]+$`)
	envValueRe = regexp.MustCompile(`^[A-Za-z0-9._:/@#-]*$`)
)

func envLines(variables map[string]string, env map[string]string, goos string) []string {
	var out []string
	keys := make([]string, 0, len(variables))
	for k := range variables {
		keys = append(keys, k)
	}
	order := func(k string) int {
		switch k {
		case "ODEA_SESSION_ID":
			return 0
		case "ODEA_SESSION_CODE":
			return 1
		case "ODEA_SESSION_PROOF":
			return 2
		}
		return 3
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && (order(keys[j]) < order(keys[j-1]) || (order(keys[j]) == order(keys[j-1]) && keys[j] < keys[j-1])); j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	for _, k := range keys {
		v := variables[k]
		if envNameRe.MatchString(k) && envValueRe.MatchString(v) {
			out = append(out, "export "+k+"="+v)
		}
	}
	d := env["ODEA_BIN_DIR"]
	if d == "" {
		d = "~/.local/bin"
	}
	folder := filepath.Clean(machine.Expand(d))
	present := false
	for _, p := range strings.Split(env["PATH"], string(os.PathListSeparator)) {
		if p != "" && filepath.Clean(machine.Expand(p)) == folder {
			present = true
		}
	}
	if l := pathLine(goos, folder, local.Exists(filepath.Join(folder, "odea")), present); l != "" {
		out = append(out, l)
	}
	return out
}

// Nothing on Windows: `odea installer` puts the binary's folder in the HKCU Path, which every session inherits.
// A Windows-style PATH line would be wrong under Git Bash.
func pathLine(goos, folder string, exists, present bool) string {
	if goos == "windows" || !exists || present {
		return ""
	}
	return `export PATH="` + folder + `:$PATH"`
}

type startServiceResponse struct {
	Output  flexString        `json:"output"`
	Refusal flexString        `json:"refusal"`
	Env     map[string]string `json:"env"`
}

func shimStart(data claudeHookInput, env map[string]string, svc contract.ShimService, output io.Writer, m contract.Machine) int {
	ignore := func(reason string) int {
		svc.Log("hook ignored: " + reason)
		return 0
	}
	if !data.Present {
		return ignore("hook input empty or unreadable (expected JSON object on stdin with session_id)")
	}
	if rawTruthy(data.AgentID) {
		return ignore("subagent (agent_id " + rawStr(data.AgentID) + "): does not speak on Odea")
	}
	if nonInteractiveLaunch(env, m) {
		return ignore("claude -p, non-interactive launch")
	}
	if env["ODEA_OFF"] == "1" {
		shim.Say(output, "Odea — ODEA_OFF=1: session not declared (to re-enable, unset ODEA_OFF; "+
			"see odea help).")
		return ignore("ODEA_OFF=1")
	}
	sig := sessionSignal(data, env, m)
	key := sig.Key
	if key == "" {
		shim.Say(output, "Odea — hook input missing session_id: session not declared.")
		return ignore("input missing session_id")
	}
	if svc.Unsubscribed(key) {
		shim.Say(output, "Odea — saved opt-out (odea off) for this conversation: session not "+
			"declared. To re-enable: odea on, then resume or compact the conversation.")
		return ignore("unsubscribed (odea off) for session " + contract.Prefix(key, 8) + "…")
	}
	if !sig.WithPID {
		shim.Say(output, "Odea — CLAUDE_PID missing from hook environment: session not declared.")
		return ignore("CLAUDE_PID missing from environment")
	}
	rawResp := svc.Send(contract.SignalStart, sig, startTimeout, true)
	if rawResp == nil {
		shim.Say(output, unavailable(m))
		return ignore("connector unreachable (" + m.LogHint() + ")")
	}
	var resp startServiceResponse
	_ = rawResp.Decode(&resp)
	if s := string(resp.Output); s != "" {
		if !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		io.WriteString(output, s)
	}
	if r := string(resp.Refusal); r != "" {
		ignore("refused by machine service (" + r + ")")
	}
	lines := envLines(resp.Env, env, m.Name())
	if f := env["CLAUDE_ENV_FILE"]; f != "" && len(lines) > 0 {
		writeClaudeEnvFile(f, lines)
	}
	return 0
}

func writeClaudeEnvFile(path string, lines []string) {
	envFile, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = envFile.Close() }()
	if hasSessionProof(lines) {
		info, err := envFile.Stat()
		if err != nil {
			return
		}
		if info.Mode().Perm()&^0o600 != 0 {
			if err := envFile.Chmod(0o600); err != nil {
				return
			}
		}
	}
	_, _ = envFile.WriteString(strings.Join(lines, "\n") + "\n")
}

func hasSessionProof(lines []string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, "export ODEA_SESSION_PROOF=") {
			return true
		}
	}
	return false
}

type preToolOutput struct {
	HookSpecificOutput preToolSpecificOutput `json:"hookSpecificOutput"`
}

type preToolSpecificOutput struct {
	HookEventName            string `json:"hookEventName"`
	PermissionDecision       string `json:"permissionDecision"`
	PermissionDecisionReason string `json:"permissionDecisionReason"`
}

// Returns deny for a writing `odea` command from a subagent; the main agent exits without a decision, never `allow`.
func shimBeforeTool(data claudeHookInput, stdin []byte, output io.Writer) int {
	if !rawTruthy(data.AgentID) {
		return 0
	}
	g, _ := grammar.Embedded()
	isWrite := func(argv []string, name string) bool {
		if g == nil {
			return false // unreadable grammar: nothing is a write (fail open)
		}
		return g.Writing(name, argv)
	}
	if reason := shim.SubagentRefusalBytes(stdin, isWrite); reason != "" {
		if s, err := compactJSON(preToolOutput{
			HookSpecificOutput: preToolSpecificOutput{
				HookEventName:            "PreToolUse",
				PermissionDecision:       "deny",
				PermissionDecisionReason: reason,
			},
		}); err == nil {
			shim.Say(output, s)
		}
	}
	return 0
}

type stopServiceResponse struct {
	Ask      flexBool   `json:"ask"`
	Question flexString `json:"question"`
}

type stopBlockOutput struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func shimStop(data claudeHookInput, env map[string]string, svc contract.ShimService, output io.Writer, m contract.Machine) int {
	if !data.Present || bool(data.StopHookActive) || rawTruthy(data.AgentID) || env["ODEA_OFF"] == "1" {
		return 0
	}
	if nonInteractiveLaunch(env, m) {
		return 0
	}
	key := strings.TrimSpace(string(data.SessionID))
	if key == "" || svc.Unsubscribed(key) {
		return 0
	}
	rawResp := svc.Send(contract.SignalEndCheck, contract.Signal{Tool: "claude-code", Key: key}, 5*time.Second, false)
	if rawResp == nil {
		return 0
	}
	var resp stopServiceResponse
	_ = rawResp.Decode(&resp)
	if !bool(resp.Ask) {
		return 0
	}
	if question := strings.TrimSpace(string(resp.Question)); question != "" {
		if s, err := compactJSON(stopBlockOutput{Decision: "block", Reason: question}); err == nil {
			shim.Say(output, s)
		}
	}
	return 0
}
