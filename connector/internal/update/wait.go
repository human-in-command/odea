package update

// The update waits until no turn is in flight before restarting the service,
// at most MaxTurnsWait: the unit's KillMode=control-group would cut the
// engines' pipes otherwise. The wait comes after the trial and before the
// replacement, so the rollback guard does not count it as a failed start.

import (
	"fmt"
	"strings"
	"time"
)

// A turn cut at the bound is lost and resumed as before (the conversation
// resumes on its own); the suspension deadline of the drain (90 s) covers it.
const (
	MaxTurnsWait  = 60 * time.Second
	TurnsWaitStep = 10 * time.Second
)

// AwaitTurns: waits until `inFlight` returns no turn any more, consulting it
// every `pas`, at most `max`. Returns true if the delay is exceeded (the
// restart will cut turns, logged). No turn in flight at the call: returns
// false right away, without sleeping or logging. `dormir` nil: time.Sleep.
// `journal` nil: silent. The elapsed time is the sum of the pauses (the
// query itself is instantaneous: a lock, a /proc).
func AwaitTurns(inFlight func() []string, max, step time.Duration, sleep func(time.Duration), journal func(string)) bool {
	if sleep == nil {
		sleep = time.Sleep
	}
	if journal == nil {
		journal = func(string) {}
	}
	turns := inFlight()
	if len(turns) == 0 {
		return false
	}
	journal(fmt.Sprintf("update: %d turn(s) in flight (%s): restart deferred until completion (at most %s)",
		len(turns), strings.Join(turns, ", "), max))
	var elapsed time.Duration
	for elapsed < max {
		d := min(step, max-elapsed)
		sleep(d)
		elapsed += d
		if turns = inFlight(); len(turns) == 0 {
			journal(fmt.Sprintf("update: no turns in flight after %s: restarting", elapsed))
			return false
		}
	}
	journal(fmt.Sprintf("update: %s timeout reached, %d turn(s) still in flight (%s): restarting anyway "+
		"(these turns are lost; conversations resume on their own with messages returned to the mailbox)",
		max, len(turns), strings.Join(turns, ", ")))
	return true
}

// WithoutTurnOf: the turns in flight except that of session `cle` — the first
// defect of the drain: `odea mettre-a-jour` run from the turn of an agent
// session is itself among the turns in flight and would wait for itself; the
// service removes the calling session's turn from the returned list. The
// designations end with the key: "conversation tenue <key>" (ZCode), "tour
// cursor-agent <key|job>" (Cursor) — so the key cannot be caught in the
// middle of a designation. Empty `cle`: the list as is (an install run from
// a terminal without a session waits for everyone, as before). Returns the
// filtered list, and yes if the key's turn was in it.
func WithoutTurnOf(turns []string, key string) ([]string, bool) {
	if key == "" {
		return turns, false
	}
	var out []string
	yes := false
	for _, t := range turns {
		if strings.HasSuffix(t, " "+key) {
			yes = true
			continue
		}
		out = append(out, t)
	}
	return out, yes
}

// ForceTurns: `odea mettre-a-jour --forcer` — the restart does not wait.
// Says clearly which turns in flight are cut (none: says nothing); returns
// true if there were any.
func ForceTurns(inFlight func() []string, journal func(string)) bool {
	if journal == nil {
		journal = func(string) {}
	}
	turns := inFlight()
	if len(turns) == 0 {
		return false
	}
	journal(fmt.Sprintf("update --force: restarting immediately, %d turn(s) in flight interrupted (%s) "+
		"(these turns are lost; conversations resume on their own with messages returned to the mailbox)",
		len(turns), strings.Join(turns, ", ")))
	return true
}
