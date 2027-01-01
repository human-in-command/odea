package turnspine

// The single verdict on a turn, for every tool. The output decides first: errProcessExited alone is no error,
// and a real exit code counts only when the output did not decide.
// An output cut before the last event is not a finished turn: its messages are kept.

import (
	"errors"
	"fmt"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

type Facts struct {
	Tool       string
	Session    string
	Settled    bool
	Aborted    bool
	Outcome    string
	ErrMessage string
	// CauseFromStderr: the reported error must not append the stderr again.
	CauseFromStderr bool
	ErrStatus       int
	Stderr          string
	Requests        int64
	Text            string
	LastTool        string
	Provider        string
	RateLimited     bool
	ShortWait       bool
	// PlanExhausted: a fact the tool read, never the words of the cause read again.
	PlanExhausted bool
	// The delay the output asked for (Retry-After header); the queue's backoff honors it over its fixed step.
	RetryAfter time.Duration
	// A transient unavailability (cold endpoint) is re-pushed soon, on the transient progression.
	// Every failed batch still counts a failure.
	Transient bool
}

// done=true: the turn completed and its messages may be acknowledged; done=false: its messages are kept.
func Classify(f Facts, exitErr error) (done bool, cause string) {
	switch {
	case f.Outcome == "" && exitErr != nil && !errors.Is(exitErr, ErrProcessExited):
		return false, fmt.Sprintf("%s: %s", f.Tool,
			Summary(WithErrors(fmt.Errorf("%s", ExitCode(exitErr)), f.Stderr).Error(), "error"))
	case !f.Settled && f.Outcome != "error" && f.Outcome != "aborted":
		return false, fmt.Sprintf("%s: turn not finished (output cut before the last event)", f.Tool)
	}
	switch {
	case f.Outcome == "error":
		if f.ErrMessage != "" {
			return false, fmt.Sprintf("%s: %s", f.Tool, Summary(f.ErrMessage, "error"))
		}
		return false, fmt.Sprintf("%s: turn ended on an error", f.Tool)
	case f.Outcome == "aborted" || f.Aborted:
		return false, fmt.Sprintf("%s: turn aborted", f.Tool)
	}
	if f.Requests == 0 && f.Text == "" {
		return false, fmt.Sprintf("%s: no assistant reply in the event stream", f.Tool)
	}
	return true, ""
}

// A quota refusal goes through the plan report, unless the tool states its plan is exhausted.
func ReportsFailure(f Facts) bool { return !f.RateLimited || f.PlanExhausted }

// Only the structured code decides: with none, the failure is a plain error, never a quota guessed from prose.
func RateLimited(outcome string, status int) bool {
	return outcome == "error" && status == 429
}

func NextUTCMidnight(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
}

func QuotaWindow(rateLimited bool, errMessage string, now time.Time) (window string, resumed time.Time, report bool) {
	if !rateLimited {
		return "", time.Time{}, false
	}
	switch {
	case contract.HasSharedFailureSign(contract.MarkWindowDay, errMessage):
		return "day", NextUTCMidnight(now), true
	case contract.HasSharedFailureSign(contract.MarkWindowCycle, errMessage):
		return "cycle", NextUTCMidnight(now), true
	default:
		// Transient upstream 429 (shared free pool): mark saturated briefly.
		return "5h", now.Add(5 * time.Minute), true
	}
}

func FirstFile(candidates []string) string {
	for _, c := range candidates {
		if c != "" && machine.IsRegularFile(c) {
			return c
		}
	}
	return ""
}
