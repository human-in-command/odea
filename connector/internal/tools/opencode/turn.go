package opencode

// One JSON event per line (measured on 1.19.6): step_start and step_finish frame each model call (tokens in step_finish), then text or error. The session id is on every event.
// `--auto` approves every permission not explicitly denied: `run` has no screen to answer them. The binary is native on every system, so no shell reads the prompt.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

type Turn struct {
	Invite     string
	Folder     string
	Resumption string
	Args       []string
	Model      string
	Variant    string
	// Modern (2.x): `run` takes neither `--dir` nor `--variant`: the folder is the
	// working directory, and the reasoning level is left to the model.
	Modern  bool
	PaidKey bool
}

// An unreadable version counts as 1.x.
func ModernCLI(version string) bool {
	n := 0
	digits := false
	for _, r := range version {
		if r < '0' || r > '9' {
			break
		}
		digits = true
		n = n*10 + int(r-'0')
		if n > 1000 {
			break
		}
	}
	return digits && n >= 2
}

// Found in the machine configuration, these options are not passed a second time.
var placedOptions = []string{"--format", "--dir", "--auto", "--session", "-s", "--model", "-m", "--variant",
	"--continue", "-c", "--fork", "--attach", "--interactive", "-i"}

var variantRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,19}$`)

func argsWithoutPlaced(args []string) []string {
	takesValue := map[string]bool{"--format": true, "--dir": true, "--session": true, "-s": true, "--model": true,
		"-m": true, "--variant": true, "--attach": true}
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
	if t.Modern {
		a := []string{"run", "--format", "json", "--print-logs", "--log-level", "error", "--auto"}
		if t.Resumption != "" {
			a = append(a, "-s", t.Resumption)
		}
		if t.Model != "" {
			a = append(a, "-m", t.Model)
		}
		return append(a, argsWithoutPlaced(t.Args)...)
	}
	a := []string{"run", "--format", "json", "--print-logs", "--log-level", "ERROR", "--dir", t.Folder, "--auto"}
	if t.Resumption != "" {
		a = append(a, "--session", t.Resumption)
	}
	if t.Model != "" {
		a = append(a, "--model", t.Model)
	}
	if t.Variant != "" {
		a = append(a, "--variant", t.Variant)
	}
	return append(a, argsWithoutPlaced(t.Args)...)
}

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
	return append([]string{bin}, turnArgs(t)...), nil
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
			Message         string            `json:"message"`
			StatusCode      int               `json:"statusCode"`
			ResponseHeaders map[string]string `json:"responseHeaders"`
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

// Lines that are not events are ignored: a cut first line, a log.
func ParseOutput(output string) Result {
	var r Result
	var text, stepText []string
	for _, l := range strings.Split(output, "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "{") {
			continue
		}
		var e event
		if json.Unmarshal([]byte(l), &e) != nil || e.Type == "" {
			continue
		}
		if r.Session == "" && SessionRe.MatchString(e.SessionID) {
			r.Session = e.SessionID
		}
		switch e.Type {
		case "step_start":
			stepText = nil
		case "text":
			if s := strings.TrimSpace(e.Part.Text); s != "" {
				stepText = append(stepText, s)
				text = stepText
			}
		case "odea_text":
			if s := strings.TrimSpace(e.Part.Text); s != "" {
				stepText = []string{s}
				text = stepText
			}
		case "step_finish":
			r.Steps++
			if t := e.Part.Tokens; t != nil {
				r.Usage.Input += t.Input
				r.Usage.Output += t.Output + t.Reasoning
				r.Usage.CacheRead += t.Cache.Read
				var cw int64
				if t.Cache.Write != nil {
					cw = *t.Cache.Write
					r.Usage.CacheWrite += cw
					r.Usage.WithCacheWrite = true
				}
				r.Usage.Requests++
				total := t.Total
				if total <= 0 {
					total = t.Input + t.Output + t.Reasoning + t.Cache.Read + cw
				}
				if total > 0 {
					r.Context = total
				}
			}
		case "error":
			if e.Error != nil {
				r.ErrMessage = strings.TrimSpace(e.Error.Data.Message)
				if r.ErrMessage == "" {
					r.ErrMessage = e.Error.Name
				}
				r.ErrStatus = e.Error.Data.StatusCode
				r.RetryAfter = parseRetryAfterHeaders(e.Error.Data.ResponseHeaders, time.Now())
			}
		}
	}
	r.Text = strings.Join(text, "\n")
	return r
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

func parseRetryAfterHeaders(headers map[string]string, now time.Time) time.Duration {
	for k, v := range headers {
		if strings.EqualFold(strings.TrimSpace(k), "retry-after") {
			return parseRetryAfterValue(v, now)
		}
	}
	return 0
}

func parseRetryAfterValue(value string, now time.Time) time.Duration {
	v := strings.TrimSpace(value)
	if v == "" {
		return 0
	}
	if s, err := strconv.Atoi(v); err == nil {
		if s > 0 {
			return time.Duration(s) * time.Second
		}
		return 0
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := t.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}

func isBusyModel(s string) bool {
	return contract.HasFailureSign(Tool, contract.MarkBusy, s)
}

func OutOfCreditSign(s string) bool {
	return contract.HasFailureSign(Tool, contract.MarkRefusal, s)
}

func summary(s, fallback string) string { return turnspine.Summary(s, fallback) }
