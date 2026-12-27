package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Single trial of a free account (#1022). When the pause of a free account ends and
// the tool never said when its limit lifts (the pause is Odea's own curve), nothing
// tells that the account works again. One launch tries it; the others choose
// elsewhere until that launch has had a successful turn, and the try expires when it
// never gives a result. The lock is the "trial" key of the account's capabilities,
// beside "backoff" (each paused quota has its own), and any write of the pause ends it.

const (
	// TrialKey is the capabilities key of the single trial.
	TrialKey = "trial"
	// TrialWindow is how long a trial holds the account without a result.
	TrialWindow = 10 * time.Minute
)

type TrialOutcome string

const (
	TrialNotNeeded   TrialOutcome = "not_needed"    // no pause, a stated one, or one still running
	TrialClaimable   TrialOutcome = "claimable"     // the pause ended without a stated time, nobody tries it
	TrialHeldByOther TrialOutcome = "held_by_other" // another launch is trying it
)

// TrialUntil reads the end of the running trial held on an account, nil when none.
func TrialUntil(caps []byte, quota string, now time.Time) *time.Time {
	_, trial := storedPause(caps, quota)
	if trial == nil {
		return nil
	}
	until, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(trial.Until))
	if err != nil || !now.Before(until) {
		return nil
	}
	u := until.UTC()
	return &u
}

// TrialOutcomeOf decides, from the account's capabilities, whether a launch aimed
// at it must claim the single trial.
func TrialOutcomeOf(caps []byte, quota string, now time.Time) TrialOutcome {
	st := ReadAccountBackoff(caps, quota)
	if st == nil || st.Stated || now.Before(st.Until) {
		return TrialNotNeeded
	}
	if TrialUntil(caps, quota, now) != nil {
		return TrialHeldByOther
	}
	return TrialClaimable
}

// TrialHeld reports whether another launch is trying the account now: the launch
// choice treats it as paused until the trial has a result or expires.
func TrialHeld(caps []byte, quota string, now time.Time) bool {
	return TrialOutcomeOf(caps, quota, now) == TrialHeldByOther
}

func ClaimableTrials(caps []byte, quota string, now time.Time) []string {
	var out []string
	for _, q := range slices.Compact(holdingQuotas([]string{quota})) {
		if TrialOutcomeOf(caps, q, now) == TrialClaimable {
			out = append(out, q)
		}
	}
	return out
}

// TrialRefusal is the 409 for a launch that names an account another launch is
// trying. confirm_exhausted lifts it, as it lifts an exhausted account.
func TrialRefusal(acc ToolAccount, until time.Time) *Refusal {
	prov := strings.ToLower(strings.TrimSpace(acc.Provider))
	label := strings.TrimSpace(acc.Label)
	if label == "" {
		label = prov
	}
	return Conflict(
		CodeAccountExhausted,
		fmt.Sprintf("The %s subscription (%s) is being tried by another launch after a pause: its limit may still hold. The try ends at the first successful turn, or at %s.",
			label, prov, until.UTC().Format("15:04 UTC")),
		"Let Odea choose with --level, wait for that launch, or confirm with --confirm-exhausted.",
	).WithDetails(map[string]any{
		"provider":   prov,
		"account_id": acc.ID,
		"label":      label,
		"trial":      true,
		"until":      until.UTC().Format(time.RFC3339),
	})
}
