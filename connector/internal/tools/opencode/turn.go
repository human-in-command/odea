package opencode

// One JSON event per line: step_start and step_finish frame each model call (tokens in
// step_finish), then text or error. The session id is on every event. `--auto` approves
// every permission not explicitly denied: `run` has no screen to answer them.

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/opencode/driver"
	"odea/connector/internal/tools/turnspine"
)

type Turn struct {
	Invite     string
	Folder     string
	Resumption string
	Args       []string
	Model      string
	Variant    string
	Major      string
	PaidKey    bool
}

var variantRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,19}$`)

func OpenCodeCommand(goos, bin string, t Turn) ([]string, error) {
	if t.Model != "" {
		if err := ModelAllowedFor(t.Model, !t.PaidKey); err != nil {
			return nil, err
		}
	}
	if t.Variant != "" && !variantRe.MatchString(t.Variant) {
		return nil, fmt.Errorf("unreadable reasoning level %q for opencode", t.Variant)
	}
	if t.Resumption != "" && !SessionRe.MatchString(t.Resumption) {
		return nil, fmt.Errorf("unreadable opencode session %q", t.Resumption)
	}
	if n, max := promptSize(t.Invite, goos), maxPrompt(goos); n > max {
		return nil, fmt.Errorf("prompt of %d %s exceeds limit of %d (%s): never truncated silently",
			n, promptUnit(goos), max, goos)
	}
	args := driverByMajor(t.Major).RunArgs(driver.TurnSpec{
		Folder:     t.Folder,
		Resumption: t.Resumption,
		Model:      t.Model,
		Variant:    t.Variant,
		ExtraArgs:  t.Args,
	})
	return append([]string{bin}, args...), nil
}

type stepTokens struct {
	Total     int64 `json:"total"`
	Input     int64 `json:"input"`
	Output    int64 `json:"output"`
	Reasoning int64 `json:"reasoning"`
	Cache     struct {
		Read  int64  `json:"read"`
		Write *int64 `json:"write"`
	} `json:"cache"`
}

type event struct {
	Type      string `json:"type"`
	SessionID string `json:"sessionID"`
	Part      struct {
		Type   string      `json:"type"`
		Text   string      `json:"text"`
		Reason string      `json:"reason"`
		Tokens *stepTokens `json:"tokens"`
	} `json:"part"`
	Error *struct {
		Name string `json:"name"`
		Data struct {
			Message    string `json:"message"`
			StatusCode int    `json:"statusCode"`
		} `json:"data"`
	} `json:"error"`
}

type Result struct {
	Session string
	Text    string
	Steps   int
	// Usage sums the finished steps' tokens; Context is the last step's total (not summed), 0 if unknown.
	Usage      turnUsage
	Context    int64
	ErrMessage string
	ErrStatus  int
	RetryAfter time.Duration
}

type turnUsage struct {
	Input, Output, CacheRead, CacheWrite, Requests int64
	WithCacheWrite                                 bool
}

func ParseOutput(output string) Result {
	return ParseOutputWith(driverByMajor("1"), output)
}

// Lines that are not events are ignored: a cut first line, a log.
func ParseOutputWith(drv driver.Driver, output string) Result {
	if drv == nil {
		drv = driverByMajor("1")
	}
	var parsed Result
	var text, stepText []string
	now := time.Now()
	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var item event
		if json.Unmarshal([]byte(line), &item) != nil || item.Type == "" {
			continue
		}
		if parsed.Session == "" && SessionRe.MatchString(item.SessionID) {
			parsed.Session = item.SessionID
		}
		text, stepText = applyOutputEvent(&parsed, drv, item, line, now, text, stepText)
	}
	parsed.Text = strings.Join(text, "\n")
	return parsed
}

func applyOutputEvent(parsed *Result, drv driver.Driver, item event, rawLine string, now time.Time, text, stepText []string) ([]string, []string) {
	switch item.Type {
	case "step_start":
		return text, nil
	case "text":
		if trimmed := strings.TrimSpace(item.Part.Text); trimmed != "" {
			stepText = append(stepText, trimmed)
			return stepText, stepText
		}
	case "odea_text":
		if trimmed := strings.TrimSpace(item.Part.Text); trimmed != "" {
			stepText = []string{trimmed}
			return stepText, stepText
		}
	case "step_finish":
		applyStepFinish(parsed, item.Part.Tokens)
	case "error":
		applyErrorEvent(parsed, drv, item, rawLine, now)
	}
	return text, stepText
}

func applyStepFinish(parsed *Result, tokens *stepTokens) {
	parsed.Steps++
	if tokens == nil {
		return
	}
	parsed.Usage.Input += tokens.Input
	parsed.Usage.Output += tokens.Output + tokens.Reasoning
	parsed.Usage.CacheRead += tokens.Cache.Read
	var cacheWrite int64
	if tokens.Cache.Write != nil {
		cacheWrite = *tokens.Cache.Write
		parsed.Usage.CacheWrite += cacheWrite
		parsed.Usage.WithCacheWrite = true
	}
	parsed.Usage.Requests++
	total := tokens.Total
	if total <= 0 {
		total = tokens.Input + tokens.Output + tokens.Reasoning + tokens.Cache.Read + cacheWrite
	}
	if total > 0 {
		parsed.Context = total
	}
}

func applyErrorEvent(parsed *Result, drv driver.Driver, item event, rawLine string, now time.Time) {
	if item.Error != nil && item.Error.Name == "StoppedByConnector" {
		parsed.ErrMessage = strings.TrimSpace(item.Error.Data.Message)
		parsed.ErrStatus = item.Error.Data.StatusCode
		parsed.RetryAfter = 0
		return
	}
	if parsedErr, ok := drv.ParseErrorEvent([]byte(rawLine), now); ok {
		parsed.ErrMessage = parsedErr.Message
		parsed.ErrStatus = parsedErr.Status
		parsed.RetryAfter = parsedErr.RetryAfter
	}
}

func (r Result) Err() error {
	switch {
	case r.ErrMessage != "" && r.ErrStatus > 0:
		return fmt.Errorf("opencode: %s (HTTP %d)", summary(r.ErrMessage, "error"), r.ErrStatus)
	case r.ErrMessage != "":
		return fmt.Errorf("opencode: %s", summary(r.ErrMessage, "error"))
	case r.Steps == 0:
		return errors.New("opencode: no finished step in JSON output")
	}
	return nil
}

func (r Result) RateLimited() bool {
	return contract.HasFailureSign(Tool, contract.MarkRefusal, r.ErrMessage, strconv.Itoa(r.ErrStatus))
}

const (
	transientRetryBase       = 5 * time.Second
	transientRetryCap        = 10 * time.Minute
	transientRetryAfterLimit = 5 * time.Minute
)

func (r Result) TransientUnavailable() bool {
	if r.RateLimited() {
		return false
	}
	return contract.HasFailureSign(Tool, contract.MarkUnavailable, r.ErrMessage, strconv.Itoa(r.ErrStatus))
}

// Backoff of 5s, 10s, 20s…, up to 10 min on a sustained outage, so a down upstream
// is not hammered (distinct from the daily 429 pauses).
func (r Result) RetryDelay(failures int) time.Duration {
	if failures < 1 {
		failures = 1
	}
	if r.TransientUnavailable() {
		if r.RetryAfter > 0 {
			return min(r.RetryAfter, transientRetryAfterLimit)
		}
		d := transientRetryBase << min(failures-1, 7)
		return min(d, transientRetryCap)
	}
	d := 30 * time.Second << min(failures-1, 5)
	return min(d, 10*time.Minute)
}

const shortWaitMax = 5 * time.Minute

var retryInRe = regexp.MustCompile(`(?i)\bretry in ((?:[0-9]+(?:\.[0-9]+)?(?:ms|h|m|s))+)`)

func retryInText(message string) time.Duration {
	parts := retryInRe.FindStringSubmatch(message)
	if parts == nil {
		return 0
	}
	delay, err := time.ParseDuration(parts[1])
	if err != nil || delay < 0 {
		return 0
	}
	return delay
}

func isShortWait(delay time.Duration) bool { return delay > 0 && delay <= shortWaitMax }

func (r Result) AnnouncedDelay() time.Duration {
	if r.RetryAfter > 0 || !r.RateLimited() {
		return r.RetryAfter
	}
	return retryInText(r.ErrMessage)
}

func (r Result) ShortWait() bool { return r.RateLimited() && isShortWait(r.AnnouncedDelay()) }

func isBusyModel(s string) bool {
	return contract.HasFailureSign(Tool, contract.MarkBusy, s)
}

func OutOfCreditSign(s string) bool {
	return contract.HasFailureSign(Tool, contract.MarkRefusal, s)
}

func summary(s, fallback string) string { return turnspine.Summary(s, fallback) }
