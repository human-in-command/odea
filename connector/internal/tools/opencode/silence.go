package opencode

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
	"odea/connector/internal/turnwatch"
)

// `opencode run` waits for hours, silently, when a free limit or a model is gone;
// its log says so at once (--print-logs sends it to the error output).

// The safety net when the log says nothing.
const turnSilenceMax = 15 * time.Minute

const stoppedByConnector = "turn stopped: "

// Read as an exhausted subscription, here and by the server, so it is set aside.
const silentTurnMessage = stoppedByConnector + "usage limit reached: nothing written for 15 minutes"

// No immediate resume on what has just refused the turn.
const stoppedTurnRetry = time.Hour

// A turn that wrote nothing at all is stuck; one that wrote something is never cut,
// since a long tool call stays quiet too.
func turnSilent(written int64, age time.Duration) bool {
	return written == 0 && age >= turnSilenceMax
}

// An exhausted plan or a withdrawn model dooms the turn; a rate limit may pass by
// itself. A busy upstream is left to OpenCode's own retries, and so are the small
// model's side calls.
func refusalLine(line string) (string, turnwatch.Verdict) {
	if !strings.Contains(line, "level=ERROR") || !strings.Contains(line, `message="stream error"`) ||
		strings.Contains(line, "small=true") {
		return "", turnwatch.Ignore
	}
	_, quoted, found := strings.Cut(line, "error.error=")
	if !found {
		return "", turnwatch.Ignore
	}
	if v, err := strconv.QuotedPrefix(quoted); err == nil {
		quoted, _ = strconv.Unquote(v)
	}
	s := strings.ToLower(quoted)
	switch {
	case isBusyModel(s):
		return "", turnwatch.Ignore
	case endpointGone(s) || OutOfCreditSign(s) && planExhausted(s) && !isShortWait(retryInText(s)):
		return summary(quoted, "refused"), turnwatch.Stop
	case OutOfCreditSign(s) && isShortWait(retryInText(s)):
		return "the provider asks to retry in " + retryInText(s).String(), turnwatch.Refused
	case OutOfCreditSign(s):
		return summary(quoted, "refused"), turnwatch.Refused
	}
	return "", turnwatch.Ignore
}

// A bare 429 or "rate limit" is a busy model: it says nothing of the plan.
func planExhausted(s string) bool {
	return contract.HasFailureSign(Tool, contract.MarkLasting, s)
}

// The shared classifier stays strict (a bare "not found" may be a file): here, in a
// stream-error line, a ": not found" suffix is the withdrawn model. stopEvent
// writes "model does not exist" for the classifier to read.
func endpointGone(lower string) bool {
	return contract.HasFailureSign(Tool, contract.MarkModelGone, lower) || contract.ModelGone(lower)
}

type stoppedErrorData struct {
	Message    string `json:"message"`
	StatusCode int    `json:"statusCode"`
}

type stoppedErrorBody struct {
	Name string           `json:"name"`
	Data stoppedErrorData `json:"data"`
}

type stoppedErrorEvent struct {
	Type  string           `json:"type"`
	Error stoppedErrorBody `json:"error"`
}

func stopEvent(message string) string {
	status := 429
	if endpointGone(strings.ToLower(message)) {
		status, message = 404, "model does not exist: "+message
	}
	if !strings.HasPrefix(message, stoppedByConnector) {
		message = stoppedByConnector + message
	}
	data, _ := json.Marshal(stoppedErrorEvent{
		Type:  "error",
		Error: stoppedErrorBody{Name: "StoppedByConnector", Data: stoppedErrorData{Message: message, StatusCode: status}},
	})
	return string(data) + "\n"
}

// The stop is an error event in its output, which every way of concluding a turn
// already reads. The output opens in append mode: a late write does not erase it.
func (a *Agent) watchTurn(c *conversation, ev *persistedTurn) {
	a.Mu.Lock()
	since := c.SpineTurnSince()
	a.Mu.Unlock()
	start, err := time.Parse(time.RFC3339Nano, since)
	if ev.PID <= 0 || ev.Output == "" || err != nil {
		return
	}
	log := turnwatch.Watch{Path: ev.Errors, Match: refusalLine}
	for {
		a.Mu.Lock()
		current, turn, finished := c.SpinePersisted() == ev, c.SpineTurn(), c.SpineTerminated()
		a.Mu.Unlock()
		if !current || finished {
			return
		}
		a.countProgress(c, ev)
		st, statErr := os.Stat(ev.Output)
		var written int64
		if statErr == nil {
			written = st.Size()
		}
		if reason, stop := log.Next(written, time.Now()); stop {
			a.stopTurn(c, ev, turn, reason)
			return
		}
		if statErr == nil && turnSilent(written, time.Since(start)) {
			a.stopTurn(c, ev, turn, silentTurnMessage)
			return
		}
		a.waitTail()
	}
}

func (a *Agent) stopTurn(c *conversation, ev *persistedTurn, turn currentTurn, reason string) {
	if turn == nil && !a.alive(ev.PID, ev.Start) {
		return
	}
	f, err := os.OpenFile(ev.Output, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	_, err = f.WriteString(stopEvent(reason))
	_ = f.Close()
	if err != nil {
		return
	}
	a.journal("conversation %s: turn stopped (pid %d): %s", c.SpineJob(), ev.PID, reason)
	if turn != nil {
		_ = turn.Stop()
		return
	}
	stopPID(ev.PID)
}

func (a *Agent) waitTail() { turnspine.WaitTail(&a.Core) }
