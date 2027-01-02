package opencode

import (
	"encoding/json"
	"os"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/opencode/driver"
	"odea/connector/internal/tools/turnspine"
	"odea/connector/internal/turnwatch"
)

// `opencode run` waits for hours, silently, when a free limit or a model is gone;
// each major driver extracts refusals from the stream where that major writes them.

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

func refusalLine(line string) (string, turnwatch.Verdict) {
	return refusalLineWith(driverByMajor("1"), line)
}

func refusalLineWith(drv driver.Driver, line string) (string, turnwatch.Verdict) {
	if drv == nil {
		drv = driverByMajor("1")
	}
	quoted, ok := drv.ExtractRefusal(line)
	if !ok {
		return "", turnwatch.Ignore
	}
	return classifyRefusal(quoted)
}

// An exhausted plan or a withdrawn model dooms the turn; a rate limit may pass by
// itself. A busy upstream is left to OpenCode's own retries.
func classifyRefusal(quoted string) (string, turnwatch.Verdict) {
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
// refusal line, a ": not found" suffix is the withdrawn model. stopEvent writes
// "model does not exist" for the classifier to read.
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
	major := c.Major
	a.Mu.Unlock()
	start, err := time.Parse(time.RFC3339Nano, since)
	if ev.PID <= 0 || ev.Output == "" || err != nil {
		return
	}
	drv := driverByMajor(major)
	watchPath := ev.Errors
	watchStdout := drv.RefusalSource() == driver.RefusalStdout
	if watchStdout {
		watchPath = ev.Output
	}
	log := turnwatch.Watch{
		Path:  watchPath,
		Match: func(line string) (string, turnwatch.Verdict) { return refusalLineWith(drv, line) },
	}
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
		progress := written
		if watchStdout {
			// Retries append JSON lines to stdout, so finished steps measure real progress.
			a.Mu.Lock()
			if c.Counted != nil {
				progress = int64(c.Counted.Steps)
			} else {
				progress = 0
			}
			a.Mu.Unlock()
		}
		if reason, stop := log.Next(progress, time.Now()); stop {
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
