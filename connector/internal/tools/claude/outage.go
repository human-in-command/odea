// Waiting messages whose wake-ups keep failing for wakeOutageThreshold, with no resume turn recorded, make the session dead: the deliverer detaches it.
// The messages stay on the machine: if the conversation comes back (reopened, re-declared), they reach it.
package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/contract"
)

// A healthy wake-up delivers within a minute (bg: 60 s at most; the -p fallback arrives on the second failure).
// Tests shorten the thresholds: they are variables.
var (
	wakeOutageThreshold = 3 * time.Minute
	noAttemptThreshold  = 10 * time.Minute
)

// Called with lmu not held.
func (c *Claude) noteWake(r *launchedConversation, reason string) {
	c.lmu.Lock()
	r.fail(reason)
	c.lmu.Unlock()
}

// Called with lmu held.
func (r *launchedConversation) fail(reason string) {
	r.wakeReason = reason
	if r.failingSince.IsZero() {
		r.failingSince = time.Now()
	}
}

// Called with lmu held.
func (r *launchedConversation) succeed() {
	r.wakeReason, r.failingSince, r.seenSince = "", time.Time{}, time.Time{}
	r.wakeFailures = 0
}

// Called with lmu held.
func (r *launchedConversation) seeWaiting(now time.Time) {
	if r.seenSince.IsZero() {
		r.seenSince = now
	}
}

func errorsExcerpt(errorsFile string, output []byte) string {
	b, _ := os.ReadFile(errorsFile)
	t := strings.TrimSpace(string(b))
	if t == "" {
		t = strings.TrimSpace(string(output))
	}
	if t == "" {
		return ""
	}
	return " : " + contract.Prefix(strings.Join(strings.Fields(t), " "), 200)
}

func oldestWait(d string) time.Time {
	var more time.Time
	for _, f := range pendingMessages(d) {
		n := filepath.Base(f)
		i := strings.Index(n, "-")
		if i <= 0 {
			continue
		}
		ms, err := strconv.ParseInt(n[:i], 10, 64)
		if err != nil {
			continue
		}
		t := time.UnixMilli(ms)
		if more.IsZero() || t.Before(more) {
			more = t
		}
	}
	return more
}

// A turn in progress (it can last) is not an outage.
func (c *Claude) wakeInOutage(key string, now time.Time) (string, bool) {
	c.lmu.Lock()
	r := c.byKey(key)
	if r == nil || r.Terminated {
		c.lmu.Unlock()
		return "", false
	}
	e := outageState{turnNoted: r.PID != 0, reason: r.wakeReason, failure: r.failingSince, seen: r.seenSince}
	c.lmu.Unlock()
	e.waiting = oldestWait(c.pendingFolder(key))
	if e.waiting.IsZero() {
		return "", false
	}
	// Claude logged out on the machine is not the conversation failing:
	// detaching it would lose its messages.
	e.loggedOut = c.logout() != ""
	reason, outage := outageDecision(e, now)
	if !outage {
		return "", false
	}
	n := len(pendingMessages(c.pendingFolder(key)))
	return fmt.Sprintf("conversation %s stopped and not woken: %d message(s) waiting for %s (%s) — relaunch needed",
		key, n, now.Sub(e.waiting).Round(time.Minute), reason), true
}

type outageState struct {
	turnNoted bool
	waiting   time.Time
	loggedOut bool
	reason    string
	failure   time.Time
	seen      time.Time
}

// A recorded turn is never an outage, running or just finished: piloter restarts the conversation after turnEnd, and only that restart's failure counts.
// Without a turn: a failure streak past wakeOutageThreshold, or noAttemptThreshold with no attempt, never judged on the age of the messages.
// A background task can hold `claude -p` open for 16 min on Windows: a turn can last that long.
func outageDecision(e outageState, now time.Time) (string, bool) {
	if e.turnNoted || e.waiting.IsZero() || e.loggedOut {
		return "", false
	}
	switch {
	case !e.failure.IsZero():
		if now.Sub(e.failure) < wakeOutageThreshold {
			return "", false
		}
		return e.reason, true
	case e.seen.IsZero() || now.Sub(e.seen) < noAttemptThreshold:
		return "", false
	default:
		return "no wake-up attempted", true
	}
}
