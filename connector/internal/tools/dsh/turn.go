package dsh

// The launcher flags (`--patch`) come right after the profile name, before the headless
// app's own flags: the launcher hands everything after its first unknown token to the app,
// which does not know `--patch`.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/connector/internal/tools/turnspine"
)

type Turn struct {
	Invite    string
	Folder    string
	SessionID string
	Patch     string
	Args      []string
}

var placedOptions = []string{
	"--json", "--session-id", "--permission-mode", "--approval-policy",
	"--add-dir", "--patch", "--profile", "--help", "-h",
}

var takesValue = map[string]bool{
	"--session-id": true, "--permission-mode": true, "--approval-policy": true,
	"--add-dir": true, "--patch": true, "--profile": true,
}

func argsWithoutPlaced(args []string) []string {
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

func DshCommand(goos, bin string, t Turn) ([]string, error) {
	if t.SessionID != "" && !SessionIDRe.MatchString(t.SessionID) {
		return nil, fmt.Errorf("unreadable dsh session id %q", t.SessionID)
	}
	if n, max := turnspine.PromptSize(t.Invite, goos), turnspine.MaxPrompt(goos); n > max {
		return nil, fmt.Errorf("prompt of %d %s exceeds limit of %d (%s): never truncated silently",
			n, turnspine.PromptUnit(goos), max, goos)
	}
	argv := []string{bin, "headless"}
	if t.Patch != "" {
		argv = append(argv, "--patch", t.Patch)
	}
	argv = append(argv, "--json", "--permission-mode", "workspace-write")
	if t.SessionID != "" {
		argv = append(argv, "--session-id", t.SessionID)
	}
	argv = append(argv, argsWithoutPlaced(t.Args)...)
	return append(argv, turnspine.CleanPrompt(t.Invite)), nil
}

// Provider-reported usage of one step; cache read is separate from input (verified on
// recorded output).
type usage struct {
	InputTokens      int64 `json:"inputTokens"`
	OutputTokens     int64 `json:"outputTokens"`
	CacheReadTokens  int64 `json:"cacheReadTokens"`
	CacheWriteTokens int64 `json:"cacheWriteTokens"`
	TotalTokens      int64 `json:"totalTokens"`
}

type Result struct {
	Session    string
	Cwd        string
	Text       string
	Usage      usage
	Requests   int64
	LastTool   string
	LastPhase  string
	Provider   string
	ErrMessage string
	ErrCode    string
	ErrStatus  int
	// Last writer wins: dsh retries internally, so the final event decides the outcome.
	outcome string
	// A `final` or pre-run `error` event closes the turn; without one it did NOT finish,
	// whatever the exit code (a killed or silently-stopped process included).
	sawFinal bool
}

type streamEvent struct {
	Type      string  `json:"type"`
	SessionID string  `json:"sessionId"`
	Cwd       string  `json:"cwd"`
	Phase     string  `json:"phase"`
	Turn      int     `json:"turn"`
	Usage     *usage  `json:"usage"`
	Reason    *reason `json:"reason"`
	Text      string  `json:"text"`
	CallID    string  `json:"callId"`
	Tool      string  `json:"tool"`
	Message   string  `json:"message"`
}

type reason struct {
	Kind  string       `json:"kind"`
	Error *streamError `json:"error"`
}

type streamError struct {
	Message string `json:"message"`
	Code    string `json:"code"`
	Status  int    `json:"status"`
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
		if r.Session == "" {
			r.Session, r.Cwd = ev.SessionID, ev.Cwd
		}
	case "status":
		if ev.Phase != "" {
			r.LastPhase = ev.Phase
		}
		if ev.Usage != nil {
			addUsage(&r.Usage, ev.Usage)
			r.Requests++
		}
		if ev.Reason != nil {
			applyReason(r, ev.Reason)
		}
	case "text":
		if ev.Text != "" {
			r.Text = ev.Text
		}
	case "tool_call":
		if ev.Tool != "" {
			r.LastTool = ev.Tool
		}
	case "final":
		r.sawFinal = true
		if ev.Reason != nil {
			applyReason(r, ev.Reason)
		}
		if ev.Text != "" {
			r.Text = ev.Text
		}
	case "error":
		r.sawFinal = true
		r.outcome = "error"
		r.ErrMessage = ev.Message
	}
}

func applyReason(r *Result, re *reason) {
	switch re.Kind {
	case "completed":
		r.outcome = "ok"
	case "error":
		r.outcome = "error"
		if re.Error != nil {
			r.ErrMessage = re.Error.Message
			r.ErrCode = re.Error.Code
			r.ErrStatus = re.Error.Status
		}
	}
}

func addUsage(t *usage, u *usage) {
	if u == nil {
		return
	}
	t.InputTokens += u.InputTokens
	t.OutputTokens += u.OutputTokens
	t.CacheReadTokens += u.CacheReadTokens
	t.CacheWriteTokens += u.CacheWriteTokens
	t.TotalTokens += u.TotalTokens
}

func (r Result) facts() turnspine.Facts {
	return turnspine.Facts{
		Tool: Tool, Settled: r.sawFinal, Outcome: r.outcome,
		ErrMessage: r.ErrMessage, ErrStatus: r.ErrStatus,
		Requests: r.Requests, Text: r.Text,
	}
}

func (r Result) Err() error {
	done, cause := turnspine.Classify(r.facts(), nil)
	if done {
		return nil
	}
	return errors.New(cause)
}

// Only the structured `status` of the error decides, never the prose.
func (r Result) RateLimited() bool {
	return turnspine.RateLimited(r.outcome, r.ErrStatus)
}

func (r Result) QuotaWindow(now time.Time) (window string, resumed time.Time, report bool) {
	return turnspine.QuotaWindow(r.RateLimited(), r.ErrMessage, now)
}
