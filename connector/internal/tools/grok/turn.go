package grok

// Verified against grok 1.0.92 `--help`. With a prompt file only its path appears in the process arguments; otherwise the prompt goes with -p.
// Each `usage` event marks one model response (a turn with tool calls emits several): the last total gives the real context fill; per-step counts are summed into turn usage.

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
	PromptFile string // when set, passed via `--prompt-file` instead of `-p` (a command line is readable by every local user)
	Folder     string
	SessionID  string
	Resumption string
	Args       []string
	Model      string
}

// placedOptions: flags owned by the connector (including safety/privacy flags
// that user `outils.grok.args` must not override or re-enable).
var placedOptions = []string{
	"--output-format", "-p", "--prompt", "--single", "--prompt-file", "--prompt-json",
	"--resume", "-r", "--session-id", "-s", "--continue", "-c", "--fork-session",
	"--model", "-m", "--yolo", "--always-approve", "--permission-mode",
	"--no-auto-update", "--auto-update", "--no-subagents", "--subagents", "--agents",
	"--telemetry", "--trace-upload", "--workspace-teleport", "--error-reporting", "--config",
}

func argsWithoutPlaced(args []string) []string {
	takesValue := map[string]bool{
		"--output-format": true, "-p": true, "--prompt": true, "--single": true,
		"--prompt-file": true, "--prompt-json": true, "--resume": true, "-r": true,
		"--session-id": true, "-s": true, "--model": true, "-m": true,
		"--permission-mode": true, "--agents": true, "--config": true,
	}
	var out []string
	for n := 0; n < len(args); n++ {
		a := args[n]
		name, _, equal := strings.Cut(a, "=")
		if slices.Contains(placedOptions, name) {
			if takesValue[name] && !equal {
				n++
			}
			continue
		}
		out = append(out, a)
	}
	return out
}

func turnArgs(t Turn) []string {
	a := []string{"--output-format", "streaming-json", "--always-approve", "--no-subagents"}
	if t.Resumption != "" {
		a = append(a, "--resume", t.Resumption)
	} else if t.SessionID != "" {
		a = append(a, "-s", t.SessionID)
	}
	if t.Model != "" {
		a = append(a, "--model", t.Model)
	}
	a = append(a, argsWithoutPlaced(t.Args)...)
	if t.PromptFile != "" {
		return append(a, "--prompt-file", t.PromptFile)
	}
	return append(a, "-p", cleanPrompt(t.Invite))
}

func GrokCommand(goos, bin string, t Turn) ([]string, error) {
	if t.Model != "" {
		if err := ModelAllowed(t.Model); err != nil {
			return nil, err
		}
	}
	if t.Resumption != "" && !SessionRe.MatchString(t.Resumption) {
		return nil, fmt.Errorf("unreadable grok session %q (expected UUID)", t.Resumption)
	}
	if t.SessionID != "" && !SessionRe.MatchString(t.SessionID) {
		return nil, fmt.Errorf("unreadable grok session ID %q (expected UUID)", t.SessionID)
	}
	if t.PromptFile == "" {
		if n, max := promptSize(t.Invite, goos), maxPrompt(goos); n > max {
			return nil, fmt.Errorf("prompt of %d %s exceeds limit of %d (%s): never truncated silently",
				n, promptUnit(goos), max, goos)
		}
	}
	return append([]string{bin}, turnArgs(t)...), nil
}

// usageFields covers snake_case (Responses/Messages API) and fallback token names.
type usageFields struct {
	InputTokens              int64  `json:"input_tokens"`
	UncachedInputTokens      int64  `json:"uncached_input_tokens"`
	PromptTokens             int64  `json:"prompt_tokens"`
	OutputTokens             int64  `json:"output_tokens"`
	CompletionTokens         int64  `json:"completion_tokens"`
	ReasoningTokens          int64  `json:"reasoning_tokens"`
	CacheReadInputTokens     int64  `json:"cache_read_input_tokens"`
	CachedTokens             int64  `json:"cached_tokens"`
	CacheCreationInputTokens *int64 `json:"cache_creation_input_tokens"`
	TotalTokens              int64  `json:"total_tokens"`
}

func (u usageFields) empty() bool {
	return u.InputTokens == 0 && u.UncachedInputTokens == 0 && u.PromptTokens == 0 &&
		u.OutputTokens == 0 && u.CompletionTokens == 0 && u.ReasoningTokens == 0 &&
		u.CacheReadInputTokens == 0 && u.CachedTokens == 0 &&
		u.CacheCreationInputTokens == nil && u.TotalTokens == 0
}

func (u usageFields) normalized() (in, out, cacheRead, cacheWrite, total int64, withCacheWrite bool) {
	in = u.InputTokens
	if in == 0 {
		in = u.UncachedInputTokens
	}
	if in == 0 {
		in = u.PromptTokens
	}
	out = u.OutputTokens
	if out == 0 {
		out = u.CompletionTokens
	}
	cacheRead = u.CacheReadInputTokens
	if cacheRead == 0 {
		cacheRead = u.CachedTokens
	}
	if u.CacheCreationInputTokens != nil {
		cacheWrite = *u.CacheCreationInputTokens
		withCacheWrite = true
	}
	total = u.TotalTokens
	sum := in + out + cacheRead + cacheWrite
	if total <= 0 || sum > total {
		total = sum
	}
	return in, out, cacheRead, cacheWrite, total, withCacheWrite
}

type streamEvent struct {
	Type        string          `json:"type"`
	SessionID   string          `json:"sessionId"`
	SessionIDSC string          `json:"session_id"`
	Model       string          `json:"model"`
	Text        string          `json:"text"`
	Content     string          `json:"content"`
	Delta       string          `json:"delta"`
	Data        json.RawMessage `json:"data"` // grok 1.0.92 streams text chunks as {"type":"text","data":"…"}; another event may carry an object there
	StopReason  string          `json:"stopReason"`
	StopSC      string          `json:"stop_reason"`
	Message     string          `json:"message"`
	Status      int             `json:"status"`
	StatusCode  int             `json:"statusCode"`
	StatusSC    int             `json:"status_code"`
	Usage       *usageFields    `json:"usage"`
	// Top-level token fields (emitted on `end` or flat `usage` events).
	usageFields
	Error *struct {
		Message    string `json:"message"`
		Status     int    `json:"status"`
		StatusCode int    `json:"statusCode"`
		Data       *struct {
			Message    string `json:"message"`
			StatusCode int    `json:"statusCode"`
		} `json:"data"`
	} `json:"error"`
}

func (e *streamEvent) session() string {
	for _, s := range []string{e.SessionID, e.SessionIDSC} {
		s = strings.TrimSpace(s)
		if SessionRe.MatchString(s) {
			return s
		}
	}
	return ""
}

func (e *streamEvent) stopReason() string {
	if e.StopReason != "" {
		return e.StopReason
	}
	return e.StopSC
}

func (e *streamEvent) usageBlock() *usageFields {
	if e.Usage != nil && !e.Usage.empty() {
		return e.Usage
	}
	if !e.usageFields.empty() {
		u := e.usageFields
		return &u
	}
	return nil
}

type turnUsage struct {
	Input, Output, CacheRead, CacheWrite, Requests int64
	WithCacheWrite                                 bool
}

type Result struct {
	Session    string
	Model      string
	Text       string
	StopReason string
	Steps      int
	Ended      bool
	HasEvents  bool
	Usage      turnUsage
	Context    int64
	ErrMessage string
	ErrStatus  int
}

func addUsageBlock(r *Result, u *usageFields) {
	in, out, cr, cw, total, withCW := u.normalized()
	r.Steps++
	r.Usage.Input += in
	r.Usage.Output += out
	r.Usage.CacheRead += cr
	r.Usage.CacheWrite += cw
	if withCW {
		r.Usage.WithCacheWrite = true
	}
	r.Usage.Requests++
	if total > 0 {
		r.Context = total
	}
}

// Non-JSON noise (startup logs, truncated lines) is ignored.
func ParseOutput(output string) Result {
	return parseTurn(output, true)
}

// `endFallback`: the `end` usage stands for the turn's only step when no `usage` event came before
// it. For a part of a turn (stepcount.go) only when no step was counted before, so none is counted twice.
func parseTurn(output string, endFallback bool) Result {
	var r Result
	var text strings.Builder
	var last endFacts
	for _, l := range strings.Split(output, "\n") {
		e, ok := streamEventOf(l)
		if !ok {
			continue
		}
		r.HasEvents = true
		noteHeader(&r, &e)
		switch e.Type {
		case "text":
			text.WriteString(e.textChunk())
		case "usage":
			addUsageEvent(&r, &e)
		case "end":
			last.note(&r, &e)
		case "error":
			r.ErrMessage, r.ErrStatus = errorOf(&e)
		}
	}
	if endFallback && r.Steps == 0 && last.usage != nil {
		addUsageBlock(&r, last.usage)
	}
	r.Text = strings.TrimSpace(text.String())
	if r.Text == "" {
		r.Text = strings.TrimSpace(last.text)
	}
	return r
}

func streamEventOf(l string) (streamEvent, bool) {
	l = strings.TrimSpace(l)
	if !strings.HasPrefix(l, "{") {
		return streamEvent{}, false
	}
	var e streamEvent
	if json.Unmarshal([]byte(l), &e) != nil || e.Type == "" {
		return streamEvent{}, false
	}
	return e, true
}

func noteHeader(r *Result, e *streamEvent) {
	if s := e.session(); s != "" && r.Session == "" {
		r.Session = s
	}
	if e.Model != "" && ModelAllowed(e.Model) == nil {
		r.Model = e.Model
	}
}

// Grok 1.0.92 streams text chunks in `data`; an object there is another event kind.
func (e *streamEvent) textChunk() string {
	for _, chunk := range []string{e.Text, e.Delta, e.Content} {
		if chunk != "" {
			return chunk
		}
	}
	if len(e.Data) > 0 && e.Data[0] == '"' {
		var s string
		if json.Unmarshal(e.Data, &s) == nil {
			return s
		}
	}
	return ""
}

func addUsageEvent(r *Result, e *streamEvent) {
	if u := e.usageBlock(); u != nil {
		addUsageBlock(r, u)
		return
	}
	r.Steps++
}

// endFacts: what the `end` events of a turn carry; the last one wins.
type endFacts struct {
	usage *usageFields
	text  string
}

func (f *endFacts) note(r *Result, e *streamEvent) {
	r.Ended = true
	if sr := e.stopReason(); sr != "" {
		r.StopReason = sr
	}
	if e.Text != "" {
		f.text = e.Text
	}
	if u := e.usageBlock(); u != nil {
		f.usage = u
	}
}

// The message and status are read from wherever grok puts them, the first one found.
func errorOf(e *streamEvent) (string, int) {
	msg := strings.TrimSpace(e.Message)
	status := firstStatus(e.StatusCode, e.Status, e.StatusSC)
	if e.Error != nil {
		msg = firstText(msg, e.Error.Message)
		status = firstStatus(status, e.Error.StatusCode, e.Error.Status)
		if d := e.Error.Data; d != nil {
			msg = firstText(msg, d.Message)
			status = firstStatus(status, d.StatusCode)
		}
	}
	if msg == "" {
		msg = "grok error"
	}
	return msg, status
}

func firstStatus(codes ...int) int {
	for _, code := range codes {
		if code != 0 {
			return code
		}
	}
	return 0
}

func firstText(have, next string) string {
	if have != "" {
		return have
	}
	return strings.TrimSpace(next)
}

func (r Result) Err() error {
	switch {
	case r.ErrMessage != "" && r.ErrStatus > 0:
		return fmt.Errorf("grok: %s (HTTP %d)", turnspine.Summary(r.ErrMessage, "error"), r.ErrStatus)
	case r.ErrMessage != "":
		return fmt.Errorf("grok: %s", turnspine.Summary(r.ErrMessage, "error"))
	case !r.Ended && r.Steps == 0:
		return errors.New("grok: no turn-end event in JSON output")
	}
	return nil
}

func (r Result) RateLimited() bool {
	return contract.HasFailureSign(Tool, contract.MarkRefusal, r.ErrMessage, strconv.Itoa(r.ErrStatus))
}

func QuotaExhaustion(r Result, errs string) (window, detail string, exhausted bool) {
	msg := r.ErrMessage
	if msg == "" && OutOfCreditSign(errs) {
		msg = turnspine.EndErrors(errs)
	}
	if !contract.HasFailureSign(Tool, contract.MarkRefusal, msg, strconv.Itoa(r.ErrStatus)) {
		return "", "", false
	}
	said := msg + " " + errs
	// Per-minute burst or temporary upstream overload is retried locally without
	// saturating the whole subscription account.
	if contract.HasFailureSign(Tool, contract.MarkBusy, said) && !contract.HasFailureSign(Tool, contract.MarkLasting, said) {
		return "", "", false
	}
	switch {
	case contract.HasFailureSign(Tool, contract.MarkWindowHours, said):
		window = "5h"
	case contract.HasFailureSign(Tool, contract.MarkWindowDay, said):
		window = "day"
	default:
		window = "week"
	}
	if msg == "" {
		msg = "HTTP 429"
	}
	return window, msg, true
}

func OutOfCreditSign(s string) bool {
	return contract.HasFailureSign(Tool, contract.MarkRefusal, s)
}
