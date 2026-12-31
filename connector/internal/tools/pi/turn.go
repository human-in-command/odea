package pi

// Totals, context fill and model are read from the session file (JSONL), never estimated.

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/tools/turnspine"
)

type Turn struct {
	Invite     string
	Folder     string
	SessionID  string
	SessionDir string
	Args       []string
	Model      string
	Thinking   string
	PaidKey    bool
}

// Stripped from the machine `args` and the spawn args when present there.
var placedOptions = []string{
	"--mode", "--print", "-p", "--no-approve", "-a", "--approve", "-na",
	"--session-dir", "--session-id", "--session", "--continue", "-c", "--resume", "-r",
	"--fork", "--no-session", "--agent-dir", "--model", "--provider", "--thinking",
	"--tools", "-t", "--exclude-tools", "-xt", "--no-tools", "-nt", "--no-builtin-tools", "-nbt",
	"--name", "--offline", "--verbose",
}

var thinkingLevels = map[string]bool{
	"off": true, "minimal": true, "low": true, "medium": true,
	"high": true, "xhigh": true, "max": true,
}

func argsWithoutPlaced(args []string) []string {
	takesValue := map[string]bool{
		"--mode": true, "--print": false, "--session-dir": true, "--session-id": true,
		"--session": true, "--resume": false, "--fork": true, "--agent-dir": true,
		"--model": true, "--provider": true, "--thinking": true, "--tools": true,
		"--exclude-tools": true, "--name": true,
	}
	var out []string
	for n := 0; n < len(args); n++ {
		a := args[n]
		name, _, equal := strings.Cut(a, "=")
		if !slicesContains(placedOptions, name) {
			out = append(out, a)
			continue
		}
		if takesValue[name] && !equal && n+1 < len(args) && !strings.HasPrefix(args[n+1], "-") {
			n++
		}
	}
	return out
}

func slicesContains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func turnArgs(t Turn) []string {
	a := []string{
		"--mode", "json",
		"--no-approve",
		"--session-dir", t.SessionDir,
		"--session-id", t.SessionID,
	}
	if t.Model != "" {
		a = append(a, "--model", t.Model)
	}
	if t.Thinking != "" && thinkingLevels[t.Thinking] {
		a = append(a, "--thinking", t.Thinking)
	}
	extra := argsWithoutPlaced(t.Args)
	return append(a, extra...)
}

func PiCommand(goos, bin string, t Turn) ([]string, error) {
	if t.SessionID == "" || !KeyRe.MatchString(t.SessionID) {
		return nil, fmt.Errorf("unreadable pi session id %q", t.SessionID)
	}
	if t.Model != "" {
		if err := ModelAllowedFor(t.Model, !t.PaidKey); err != nil {
			return nil, err
		}
	}
	if t.Thinking != "" && !thinkingLevels[t.Thinking] {
		return nil, fmt.Errorf("unreadable thinking level %q for pi", t.Thinking)
	}
	if n, max := promptSize(t.Invite, goos), maxPrompt(goos); n > max {
		return nil, fmt.Errorf("prompt of %d %s exceeds limit of %d (%s): never truncated silently",
			n, promptUnit(goos), max, goos)
	}
	argv := append([]string{bin}, turnArgs(t)...)
	argv = append(argv, "--", cleanPrompt(t.Invite))
	return argv, nil
}

// `input` is the fresh input only: cached tokens are `cacheRead`, never inside it.
type usage struct {
	Input          int64  `json:"input"`
	Output         int64  `json:"output"`
	CacheRead      int64  `json:"cacheRead"`
	CacheWrite     int64  `json:"-"`
	CacheWriteRaw  *int64 `json:"cacheWrite"`
	WithCacheWrite bool   `json:"-"`
	Total          int64  `json:"totalTokens"`
}

// The same formula as Pi's calculateContextTokens: totalTokens when present, else the sum.
func contextTokens(u usage) int64 {
	if u.Total > 0 {
		return u.Total
	}
	cw := u.CacheWrite
	if u.CacheWriteRaw != nil {
		cw = *u.CacheWriteRaw
	}
	return u.Input + u.Output + u.CacheRead + cw
}

type Result struct {
	Session    string
	Cwd        string
	Model      string
	Provider   string
	Thinking   string
	Text       string
	Usage      usage
	Requests   int64
	LastTool   string
	ErrMessage string
	ErrStatus  int
	Settled    bool
	Aborted    bool
	// Last writer wins: a 429 followed by a successful retry is a success.
	outcome string
}

type streamEvent struct {
	Type         string         `json:"type"`
	ID           string         `json:"id"`
	Cwd          string         `json:"cwd"`
	Message      *streamMessage `json:"message"`
	Attempt      int            `json:"attempt"`
	Success      *bool          `json:"success"`
	ErrorMessage string         `json:"errorMessage"`
	FinalError   string         `json:"finalError"`
	Aborted      *bool          `json:"aborted"`
	ToolName     string         `json:"toolName"`
}

type streamMessage struct {
	Role          string          `json:"role"`
	Content       json.RawMessage `json:"content"`
	Provider      string          `json:"provider"`
	Model         string          `json:"model"`
	Usage         *usage          `json:"usage"`
	StopReason    string          `json:"stopReason"`
	ErrorMessage  string          `json:"errorMessage"`
	ThinkingLevel string          `json:"thinkingLevel"`
}

func assistantText(raw json.RawMessage) string {
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var sb strings.Builder
	for _, b := range blocks {
		if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
			if sb.Len() > 0 {
				sb.WriteString("\n")
			}
			sb.WriteString(b.Text)
		}
	}
	return sb.String()
}

func ParseEvents(output string) Result {
	var r Result
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var ev streamEvent
		if json.Unmarshal([]byte(line), &ev) != nil || ev.Type == "" {
			continue
		}
		applyEvent(&r, &ev)
	}
	return r
}

func applyEvent(r *Result, ev *streamEvent) {
	switch ev.Type {
	case "session":
		r.Session, r.Cwd = ev.ID, ev.Cwd
	case "message_end":
		applyMessageEnd(r, ev.Message)
	case "auto_retry_start":
		applyRetryStart(r, ev.ErrorMessage)
	case "auto_retry_end":
		applyRetryEnd(r, ev)
	case "agent_settled":
		r.Settled = true
		if ev.Aborted != nil {
			r.Aborted = *ev.Aborted
		}
	case "tool_execution_start":
		if ev.ToolName != "" {
			r.LastTool = ev.ToolName
		}
	}
}

func applyMessageEnd(r *Result, m *streamMessage) {
	if m == nil || m.Role != "assistant" {
		return
	}
	if m.StopReason == "error" || m.StopReason == "aborted" {
		r.outcome = m.StopReason
		if r.Provider == "" && m.Provider != "" {
			r.Provider = m.Provider
		}
		if m.ErrorMessage != "" {
			r.ErrMessage = m.ErrorMessage
			r.ErrStatus = structuredCode(m.ErrorMessage)
		}
		return
	}
	r.outcome = "ok"
	if m.Usage != nil {
		addUsage(&r.Usage, m.Usage)
		r.Requests++
	}
	if m.Provider != "" || m.Model != "" {
		r.Provider = m.Provider
		r.Model = m.Model
		if m.Provider != "" {
			r.Model = m.Provider + "/" + m.Model
		}
	}
	if m.ThinkingLevel != "" {
		r.Thinking = m.ThinkingLevel
	}
	if t := assistantText(m.Content); t != "" {
		r.Text = t
	}
}

func applyRetryStart(r *Result, msg string) {
	if msg == "" {
		return
	}
	r.ErrMessage = msg
	if c := structuredCode(msg); c != 0 {
		r.ErrStatus = c
	}
}

func applyRetryEnd(r *Result, ev *streamEvent) {
	if ev.Success == nil {
		return
	}
	if *ev.Success {
		r.outcome = "ok"
		return
	}
	r.outcome = "error"
	if ev.FinalError != "" {
		r.ErrMessage = ev.FinalError
	}
	if c := structuredCode(r.ErrMessage); c != 0 {
		r.ErrStatus = c
	}
}

// The provider error's status: the `429: ` prefix, or a JSON `code` field.
var (
	codePrefixRe = regexp.MustCompile(`^([1-5][0-9][0-9])\s*:`)
	codeFieldRe  = regexp.MustCompile(`"code"\s*:\s*"?([0-9]{3})"?`)
)

func structuredCode(msg string) int {
	if m := codePrefixRe.FindStringSubmatch(strings.TrimSpace(msg)); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	if m := codeFieldRe.FindStringSubmatch(msg); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	return 0
}

func (r Result) facts() turnspine.Facts {
	return turnspine.Facts{
		Tool: Tool, Settled: r.Settled, Aborted: r.Aborted, Outcome: r.outcome,
		ErrMessage: r.ErrMessage, ErrStatus: r.ErrStatus, Requests: r.Requests, Text: r.Text,
	}
}

// The verdict is the shared Classify's (turnspine): no exit error here, the output decides.
func (r Result) Err() error {
	done, cause := turnspine.Classify(r.facts(), nil)
	if done {
		return nil
	}
	return errors.New(cause)
}

// Only the structured code decides: with none, the failure is a plain error, never a quota guessed from prose.
func (r Result) RateLimited() bool {
	return turnspine.RateLimited(r.outcome, r.ErrStatus)
}

func (r Result) QuotaWindow(now time.Time) (window string, resumed time.Time, report bool) {
	return turnspine.QuotaWindow(r.RateLimited(), r.ErrMessage, now)
}
