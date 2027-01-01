package update

// The restart waits for turns in flight, at most MaxTurnsWait: the unit's KillMode=control-group would cut the engines' pipes otherwise.
// The wait runs after the trial and before the replacement, so the rollback guard does not count it as a failed start.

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

// The calling session's own turn is removed: `odea mettre-a-jour` run from an agent turn would otherwise wait for itself.
// Designations end with the key ("conversation tenue <key>" for ZCode, "tour cursor-agent <key|job>" for Cursor), so a key cannot be caught in the middle of a designation.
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
