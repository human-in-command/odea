package domain

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// An account carries two different pauses, each in its own capabilities key, so that nothing reads one for the other (#942).
// AccountBackoffKey: the account was refused and can stop working; the launch choice and the screens say so.
// QuotaReadBackoffKey: the provider refused to be measured; it only delays the next reading, and the subscription keeps working on its last known measure.

const (
	AccountBackoffBase        = 10 * time.Minute
	AccountBackoffCap         = time.Hour
	AccountBackoffResetWindow = 2 * time.Hour
	// A usage limit usually lasts hours, so retrying after minutes only fails again.
	UsageLimitBackoffBase        = time.Hour
	UsageLimitBackoffCap         = 8 * time.Hour
	UsageLimitBackoffResetWindow = 12 * time.Hour
	maxBackoffReasonRunes        = 120
)

const (
	QuotaSourceOutOfCredit   = "out_of_credit"
	QuotaSourceBackoff       = "backoff"
	QuotaReliabilityOfficial = "official"
	QuotaReliabilityObserved = "observed"
)

// A time Odea computed says nothing of when the limit really lifts.
func ResetIsStated(w QuotaWindow) bool {
	if w.Source == QuotaSourceOutOfCredit || w.Source == QuotaSourceBackoff {
		return w.Reliability == QuotaReliabilityOfficial
	}
	return true
}

const (
	AccountBackoffKey   = "backoff"
	QuotaPauseKey       = "quota_backoffs"
	QuotaReadBackoffKey = "read_backoff"
)

type AccountBackoff struct {
	N      int       `json:"n"`
	Until  time.Time `json:"until"`
	Reason string    `json:"reason,omitempty"`
	Stated bool      `json:"stated,omitempty"`
	At     time.Time `json:"at"`
}

func AccountBackoffDelay(n int) time.Duration {
	if n <= 1 {
		return AccountBackoffBase
	}
	d := AccountBackoffBase
	for i := 1; i < n; i++ {
		if d >= AccountBackoffCap {
			return AccountBackoffCap
		}
		d *= 2
	}
	if d > AccountBackoffCap {
		return AccountBackoffCap
	}
	return d
}

func UsageLimitBackoffDelay(n int) time.Duration {
	return usageLimitDelayUpTo(n, UsageLimitBackoffCap)
}

func usageLimitDelayUpTo(n int, ceiling time.Duration) time.Duration {
	d := UsageLimitBackoffBase
	for i := 1; i < n; i++ {
		d *= 2
		if d >= ceiling {
			return ceiling
		}
	}
	return d
}

func BackoffDelayFor(reason string, n int) (delay, resetWindow time.Duration) {
	if isQuotaPause(reason) {
		return UsageLimitBackoffDelay(n), UsageLimitBackoffResetWindow
	}
	return AccountBackoffDelay(n), AccountBackoffResetWindow
}

func storedPause(caps []byte, quota string) (backoff, trial *apiv3.StoredBackoff) {
	stored := ReadCapabilities(caps)
	if quota == "" {
		return stored.Backoff, stored.Trial
	}
	return stored.QuotaBackoffs[quota].Backoff, stored.QuotaBackoffs[quota].Trial
}

func PauseKeys(caps []byte) []string {
	return append([]string{""}, slices.Sorted(maps.Keys(ReadCapabilities(caps).QuotaBackoffs))...)
}

func holdingQuotas(scopes []string) []string {
	return append([]string{""}, nonEmptyScopes(scopes)...)
}

func ReadAccountBackoff(caps []byte, quota string) *AccountBackoff {
	stored, _ := storedPause(caps, quota)
	if stored == nil {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(stored.Until))
	if err != nil {
		return nil
	}
	at, _ := time.Parse(time.RFC3339Nano, stored.At)
	return &AccountBackoff{
		N:      max(stored.N, 0),
		Until:  parsed.UTC(),
		Reason: SanitizeBackoffReason(stored.Reason),
		Stated: stored.Stated,
		At:     at.UTC(),
	}
}

func ActiveAccountBackoff(caps []byte, scopes []string, now time.Time) *AccountBackoff {
	var last *AccountBackoff
	for _, quota := range holdingQuotas(scopes) {
		if st := ReadAccountBackoff(caps, quota); st != nil && now.Before(st.Until) &&
			(last == nil || st.Until.After(last.Until)) {
			last = st
		}
	}
	return last
}

func WriteAccountBackoff(caps []byte, quota string, st *AccountBackoff) []byte {
	root := rawObject(caps)
	if quota == "" {
		writePause(root, st)
	} else {
		quotas := rawObject(root[QuotaPauseKey])
		if st == nil {
			delete(quotas, quota)
		} else {
			entry := rawObject(quotas[quota])
			writePause(entry, st)
			quotas[quota] = storedValue(entry)
			// A new failure ends the account's trial too: it would hold the other quotas.
			if _, ok := root[TrialKey]; ok {
				root[TrialKey] = json.RawMessage("null")
			}
		}
		if len(quotas) == 0 {
			delete(root, QuotaPauseKey)
		} else {
			root[QuotaPauseKey] = storedValue(quotas)
		}
	}
	b, err := json.Marshal(root)
	if err != nil {
		return caps
	}
	return b
}

func rawObject(raw []byte) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage)
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	if out == nil {
		out = make(map[string]json.RawMessage)
	}
	return out
}

func writePause(entry map[string]json.RawMessage, st *AccountBackoff) {
	// Writing the pause ends the single trial. An explicit null, not a missing key, so
	// that a writer holding an older read cannot be taken for one that kept the trial.
	if _, ok := entry[TrialKey]; ok {
		entry[TrialKey] = json.RawMessage("null")
	}
	if st == nil {
		delete(entry, AccountBackoffKey)
		return
	}
	stored := apiv3.StoredBackoff{
		N:      st.N,
		Until:  st.Until.UTC().Format(time.RFC3339Nano),
		Reason: SanitizeBackoffReason(st.Reason),
		Stated: st.Stated,
	}
	if !st.At.IsZero() {
		stored.At = st.At.UTC().Format(time.RFC3339Nano)
	}
	entry[AccountBackoffKey] = storedValue(stored)
}

func LiftPausesOnSuccess(caps []byte, quota string, shared, afterTurn bool, now time.Time) ([]byte, bool) {
	lifted := false
	for _, q := range holdingQuotas([]string{quota}) {
		if ReadAccountBackoff(caps, q) == nil || (shared && !HasSharedPause(caps, q)) ||
			(!afterTurn && TrialUntil(caps, q, now) != nil) {
			continue
		}
		caps, lifted = WriteAccountBackoff(caps, q, nil), true
	}
	return caps, lifted
}

// Odea's own default (OutOfCreditResetsAt) is never passed here.
func StatedReset(reported *time.Time, now time.Time) *time.Time {
	if reported == nil || reported.IsZero() || !reported.UTC().After(now) {
		return nil
	}
	t := reported.UTC()
	return &t
}

// The counter restarts at 1 when the kind of failure changes (a usage limit after 503s, or the reverse).
// A reset time the tool gave replaces the curve after a usage limit, earlier or later, since the tool knows better.
// After any other failure it only lengthens the wait.
func AdvanceAccountBackoff(prev *AccountBackoff, reason string, now time.Time, statedReset *time.Time) AccountBackoff {
	return advanceBackoff(BackoffDelayFor, prev, reason, now, statedReset)
}

func advanceBackoff(delayFor func(string, int) (time.Duration, time.Duration), prev *AccountBackoff, reason string, now time.Time, statedReset *time.Time) AccountBackoff {
	nowUTC := now.UTC()
	if prev != nil && prev.N > 0 && nowUTC.Before(prev.Until) && isQuotaPause(prev.Reason) == isQuotaPause(reason) {
		out := *prev
		if r := StatedReset(statedReset, nowUTC); r != nil && (isQuotaPause(reason) || r.After(out.Until)) {
			out.Until, out.Stated = *r, true
		}
		return out
	}
	n := 1
	_, window := delayFor(reason, 1)
	if prev != nil && prev.N > 0 && nowUTC.Sub(prev.Until) < window &&
		isQuotaPause(prev.Reason) == isQuotaPause(reason) {
		n = prev.N + 1
	}
	delay, _ := delayFor(reason, n)
	until := nowUTC.Add(delay)
	stated := false
	if r := StatedReset(statedReset, nowUTC); r != nil && (isQuotaPause(reason) || r.After(until)) {
		until, stated = *r, true
	}
	if prev != nil && prev.N > 0 && nowUTC.Before(prev.Until) && until.Before(prev.Until) {
		return *prev
	}
	return AccountBackoff{
		N:      n,
		Until:  until,
		Reason: SanitizeBackoffReason(reason),
		Stated: stated,
		At:     nowUTC,
	}
}

// A gateway refusing for too many concurrent requests (Requesty at a zero balance) is such a wait, not a failure.
// A bare 429 or "rate limit" is one busy model and sets nothing aside: the account's other models still answer.
func IsFailureTriggeringBackoff(errText string) bool {
	s := strings.ToLower(strings.TrimSpace(errText))
	if s == "" {
		return false
	}
	if strings.Contains(s, "model") && strings.Contains(s, "does not exist") {
		return true
	}
	for _, needle := range []string{
		"503",
		"502",
		"quota",
		"per-day",
		"per day",
		"spending limit",
		"key limit",
		"usage limit",
		"credit",
		"insufficient",
		"overloaded",
		"concurren",
		"service unavailable",
		"temporarily unavailable",
	} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

func SanitizeBackoffReason(raw string) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if s == "" {
		return ""
	}
	if r := []rune(s); len(r) > maxBackoffReasonRunes {
		return string(r[:maxBackoffReasonRunes])
	}
	return s
}

// Shown as full windows of the paused quota, so that everything reading quotas treats it as exhausted; a gone model or an unavailable upstream does not.
// A pause just over is still listed: its past reset is what wakes the sessions it held.
func BackoffQuotaWindows(accounts []ToolAccount, now time.Time) []QuotaWindow {
	var out []QuotaWindow
	for _, acc := range accounts {
		caps := PauseCapabilities(acc)
		for _, quota := range PauseKeys(caps) {
			st := ReadAccountBackoff(caps, quota)
			if st == nil || !isQuotaPause(st.Reason) || now.Sub(st.Until) >= AccountBackoffResetWindow {
				continue
			}
			full, until := 100.0, st.Until
			// The measure of a finished pause predates its end: a measure after a
			// reset would mean the reset is already known, and nothing would wake.
			measured := now
			if !now.Before(until) {
				measured = until.Add(-time.Second)
			}
			reliability := QuotaReliabilityObserved
			if st.Stated {
				reliability = QuotaReliabilityOfficial
			}
			out = append(out, QuotaWindow{
				ToolAccountID: acc.ID, Scope: quota, WindowName: "5h", Utilization: &full, ResetsAt: &until,
				MeasuredAt: measured, Source: QuotaSourceBackoff, Reliability: reliability,
			})
		}
	}
	return out
}

// A limit on concurrent requests is a short wait, whatever else its message says.
func isQuotaPause(reason string) bool {
	s := strings.ToLower(reason)
	if strings.Contains(s, "concurren") {
		return false
	}
	for _, needle := range []string{
		"quota", "usage limit", "key limit", "spending limit", "credit", "insufficient",
		"month", "per-day", "per day", "daily", "budget", "billing", "balance",
	} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}
