package domain

import (
	"strings"
	"time"
)

// None of the rules below reads a text.
const (
	TurnCutMaxWait = 10 * time.Minute

	LineageLeftWindow = 24 * time.Hour
)

type TurnCutAction string

const (
	TurnCutSwitch TurnCutAction = "switch"
	TurnCutWait   TurnCutAction = "wait"
	TurnCutHold   TurnCutAction = "hold"
	TurnCutResume TurnCutAction = "resume"
)

// A time Odea computed (the default after an out-of-credit refusal, the end of a pause curve)
// is no statement: with one of them, or with no reset at all, the time is unknown.
func TurnCutResetsAt(windows []QuotaWindow, scopes []string, now time.Time) *time.Time {
	var latest *time.Time
	blocking := false
	for _, w := range filterWindowsByScopes(windows, scopes) {
		if !WindowEnabled(w, now) || w.Utilization == nil || *w.Utilization < WallThreshold {
			continue
		}
		blocking = true
		if w.ResetsAt == nil || !ResetIsStated(w) {
			return nil
		}
		if latest == nil || w.ResetsAt.After(*latest) {
			r := w.ResetsAt.UTC()
			latest = &r
		}
	}
	if !blocking {
		return nil
	}
	return latest
}

func DecideTurnCut(waitUntil *time.Time, limitOn bool, resetsAt *time.Time, now time.Time) (TurnCutAction, time.Time) {
	if waitUntil != nil {
		if now.Before(waitUntil.Add(CreditResetWakeDelay)) {
			return TurnCutHold, *waitUntil
		}
		if limitOn {
			return TurnCutSwitch, time.Time{}
		}
		return TurnCutResume, *waitUntil
	}
	if resetsAt != nil && resetsAt.After(now) && resetsAt.Sub(now) <= TurnCutMaxWait {
		return TurnCutWait, *resetsAt
	}
	return TurnCutSwitch, time.Time{}
}

type LeftAccount struct {
	AccountID int64
	LeftAt    time.Time
	Model     string
	Tool      string
	Provider  string
}

func LeftAccountsTried(left []LeftAccount, now time.Time) []TriedAttempt {
	var out []TriedAttempt
	for _, l := range left {
		if l.AccountID <= 0 || l.LeftAt.After(now) || now.Sub(l.LeftAt) >= LineageLeftWindow {
			continue
		}
		attempt := TriedAttempt{Account: l.AccountID}
		if model := strings.TrimSpace(l.Model); model != "" && !IsToolOwnPick(model) &&
			len(nonEmptyScopes(ScopesForModel(l.Tool, model, l.Provider))) > 0 {
			attempt.Model = model
		}
		out = append(out, attempt)
	}
	return out
}

func TurnCutAwaitsSession(cutAt *time.Time, neverWorked bool) bool {
	return cutAt != nil && !neverWorked
}
