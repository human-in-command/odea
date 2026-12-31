package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Single trial of a paused account (#1022): when the tool never says when its limit lifts, nothing tells the account works again.
// One launch tries it; the others choose elsewhere until that launch has a successful turn, and the try expires without a result.
// The lock is the 'trial' key of the capabilities document, beside 'backoff'; writing a pause ends it.

const (
	TrialKey    = "trial"
	TrialWindow = 10 * time.Minute
)

type TrialOutcome string

const (
	TrialNotNeeded   TrialOutcome = "not_needed"
	TrialClaimable   TrialOutcome = "claimable"
	TrialHeldByOther TrialOutcome = "held_by_other"
)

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
	).
		WithDetail("provider", prov).
		WithDetail("account_id", acc.ID).
		WithDetail("label", label).
		WithDetail("trial", true).
		WithDetail("until", until.UTC().Format(time.RFC3339))
}
