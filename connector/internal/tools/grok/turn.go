package grok

// A Grok Build turn (verified against grok 1.0.92 `--help`):
//
//	grok --output-format streaming-json --always-approve --no-subagents
//	  [-s <uuid> | --resume <uuid>] [--model <id>]
//	  (--prompt-file <path> | -p <prompt>)
//
// When a prompt file is available, only its path appears in the process
// arguments. Otherwise the adapter passes the prompt directly with -p.
//
// `--output-format streaming-json` writes newline-delimited JSON events:
//
//	{"type":"text","text":"…"}
//	{"type":"thought","text":"…"}
//	{"type":"tool_call","toolCallId":"…","toolName":"…"}
//	{"type":"tool_call_update","toolCallId":"…","status":"…"}
//	{"type":"usage","messageId":"…","stopReason":"…","usage":{"input_tokens":…,"output_tokens":…,"cache_read_input_tokens":…,"cache_creation_input_tokens":…}}
//	{"type":"end","stopReason":"end_turn","sessionId":"…","input_tokens":…,"output_tokens":…}
//	{"type":"error","message":"…","statusCode":429}
//
// Each `usage` event marks one model response; a turn with tool calls emits
// several. The last `usage` event's total gives the real context fill level of
// the last model call, while per-step counts are summed into turn usage.
//
// The turn process itself (start, output files, pid) lives in the shared
// spine (tools/turnspine/process.go).

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"odea/connector/internal/tools/turnspine"
)

// Turn: what a turn asks of the `grok` CLI.
type Turn struct {
	Invite     string
	PromptFile string // when set, passed via `--prompt-file` instead of `-p` (a command line is readable by every local user)
	Folder     string
	SessionID  string   // initial UUID fixed by the connector (`-s <uuid>`)
	Resumption string   // existing session UUID (`--resume <uuid>`)
	Args       []string // extra machine configuration args (`outils.grok.args`)
	Model      string   // spawn model (`--model <id>`)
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

// argsWithoutPlaced filters connector-managed options out of user args.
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

// turnArgs builds the CLI argument vector for a headless Grok Build turn.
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

// GrokCommand (pure): validates the turn parameters and builds argv.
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

// streamEvent: one NDJSON line emitted by `grok --output-format streaming-json`.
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

// Result: parsed summary of a Grok Build turn's streaming-json output.
type Result struct {
	Session    string // Grok session UUID if observed in the stream
	Model      string // model name if reported in the stream
	Text       string // concatenated assistant text
	StopReason string // stop reason from `end`
	Steps      int    // number of `usage` boundaries (model calls)
	Ended      bool   // whether an `end` event was received
	HasEvents  bool   // whether any valid JSON event was parsed
	Usage      turnUsage
	Context    int64 // context fill level of the LAST model call (0 if unknown)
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

// ParseOutput (pure): reads a `streaming-json` output line by line, ignoring
// non-JSON noise (startup logs, truncated lines).
func ParseOutput(output string) Result {
	return parseTurn(output, true)
}

// parseTurn (pure): ParseOutput for a whole turn, or for a part of one being
// counted while it runs (stepcount.go). `endFallback` says whether the usage of
// the `end` event stands for the turn's single step when no `usage` event came
// before it: true for a whole turn, and for a part only when no step was counted
// before that part, so that a step is never counted twice.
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

// streamEventOf (pure): the event of one output line; false for noise (startup
// logs, truncated lines, lines without a type).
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

// noteHeader: the session and the model an event names, when they are known.
func noteHeader(r *Result, e *streamEvent) {
	if s := e.session(); s != "" && r.Session == "" {
		r.Session = s
	}
	if e.Model != "" && ModelAllowed(e.Model) == nil {
		r.Model = e.Model
	}
}

// textChunk (pure): the text an event carries, wherever grok puts it. Grok
// 1.0.92 streams text chunks in `data`; an object there is another event kind.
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

// addUsageEvent: a `usage` event is one step (a model response); its usage is
// added when it has one.
func addUsageEvent(r *Result, e *streamEvent) {
	if u := e.usageBlock(); u != nil {
		addUsageBlock(r, u)
		return
	}
	r.Steps++
}

// endFacts: what the `end` events of a turn carry; the last one wins.
type endFacts struct {
	usage *usageFields // the usage of the last `end` event
	text  string       // its text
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

// errorOf (pure): the message and the HTTP status of an `error` event, read from
// wherever grok puts them, the first one found.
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

// firstStatus (pure): the first HTTP status that is set (0 when none is).
func firstStatus(codes ...int) int {
	for _, code := range codes {
		if code != 0 {
			return code
		}
	}
	return 0
}

// firstText (pure): the message so far when it is set, else the trimmed next one.
func firstText(have, next string) string {
	if have != "" {
		return have
	}
	return strings.TrimSpace(next)
}

// Err returns the turn error, or nil when the turn completed cleanly.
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

// RateLimited reports whether the turn failed due to HTTP 429 or a quota/rate
// limit message.
func (r Result) RateLimited() bool {
	return r.ErrStatus == 429 || (r.ErrMessage != "" && OutOfCreditSign(r.ErrMessage))
}

// QuotaExhaustion (pure): classifies a failed turn's error + stderr into a
// reportable xAI account exhaustion `(window, detail, true)`, or `("", "", false)`
// when the error is unrelated or a short per-minute/upstream burst.
func QuotaExhaustion(r Result, errs string) (window, detail string, exhausted bool) {
	msg := r.ErrMessage
	if msg == "" && OutOfCreditSign(errs) {
		msg = turnspine.EndErrors(errs)
	}
	if r.ErrStatus != 429 && !OutOfCreditSign(msg) {
		return "", "", false
	}
	low := strings.ToLower(msg + " " + errs)
	// Per-minute burst or temporary upstream overload is retried locally without
	// saturating the whole subscription account.
	for _, transient := range []string{"upstream", "per minute", "per-minute", "rpm", "tpm", "try again in a few seconds"} {
		if strings.Contains(low, transient) && !strings.Contains(low, "quota") && !strings.Contains(low, "weekly") && !strings.Contains(low, "credit") {
			return "", "", false
		}
	}
	switch {
	case strings.Contains(low, "5h") || strings.Contains(low, "five hour") || strings.Contains(low, "5-hour"):
		window = "5h"
	case strings.Contains(low, "daily") || strings.Contains(low, "per day") || strings.Contains(low, "per-day"):
		window = "jour"
	default:
		window = "week"
	}
	if msg == "" {
		msg = "HTTP 429"
	}
	return window, msg, true
}

// OutOfCreditSign (pure): detects quota exhaustion or rate-limit phrases.
func OutOfCreditSign(s string) bool {
	s = strings.ToLower(s)
	for _, m := range []string{
		"rate-limited", "rate limit", "ratelimit", "quota exceeded",
		"insufficient credits", "out of credits", "credit balance",
		"too many requests", "usage limit", "weekly limit",
		"http 429", "status 429", "code 429", "error 429",
	} {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}
