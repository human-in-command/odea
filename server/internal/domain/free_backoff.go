package domain

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// Failure -> retry_at pause of a free account, under "backoff" (whole account) or
// "quota_backoffs" (one quota, stored apart). Past Until, the next real launch retries it.
//
// An account carries two different pauses, each in its own capabilities key, so
// that nothing reads one for the other (#942):
//   - AccountBackoffKey: the account was refused (failed launch or turn, an
//     out-of-credit notice). It can stop working, and the launch choice and the
//     screens say so.
//   - QuotaReadBackoffKey: the provider refused to be measured (a 429 on its
//     usage endpoint). It only delays the next reading; the subscription keeps
//     working with its last known measure.

const (
	// AccountBackoffBase is the first cooldown duration after a free provider failure.
	AccountBackoffBase = 10 * time.Minute
	// AccountBackoffCap bounds repeated cooldown growth.
	AccountBackoffCap = time.Hour
	// AccountBackoffResetWindow resets the exponential attempt counter if no failure
	// occurred within this window after the previous cooldown expired.
	AccountBackoffResetWindow = 2 * time.Hour
	// UsageLimitBackoffBase is the first cooldown after a usage-limit refusal: such
	// a limit usually lasts hours, so trying again after minutes only fails again.
	UsageLimitBackoffBase = time.Hour
	// UsageLimitBackoffCap bounds the growth of the usage-limit cooldown.
	UsageLimitBackoffCap = 8 * time.Hour
	// UsageLimitBackoffResetWindow resets the usage-limit attempt counter, as
	// AccountBackoffResetWindow does for a transient failure.
	UsageLimitBackoffResetWindow = 12 * time.Hour
	maxBackoffReasonRunes        = 120
)

const (
	// QuotaSourceOutOfCredit marks a window written after a refusal, QuotaSourceBackoff
	// the window a pause of a free account shows. The reset time of such a window is
	// Odea's own (a default, the end of a pause curve) unless its reliability says
	// the tool gave it (QuotaReliabilityOfficial).
	QuotaSourceOutOfCredit = "out_of_credit"
	QuotaSourceBackoff     = "backoff"
	// QuotaReliabilityOfficial: the provider or tool stated the value.
	QuotaReliabilityOfficial = "official"
	QuotaReliabilityObserved = "observed"
)

// ResetIsStated reports whether a window's reset time is one a tool gave. A time
// Odea computed (default after an out-of-credit refusal, end of a pause curve) says
// nothing of when the limit really lifts.
func ResetIsStated(w QuotaWindow) bool {
	if w.Source == QuotaSourceOutOfCredit || w.Source == QuotaSourceBackoff {
		return w.Reliability == QuotaReliabilityOfficial
	}
	return true
}

const (
	// AccountBackoffKey is the capabilities key of the account pause.
	AccountBackoffKey = "backoff"
	QuotaPauseKey     = "quota_backoffs"
	// QuotaReadBackoffKey is the capabilities key of the pause between two meter
	// readings. No account reader looks at it.
	QuotaReadBackoffKey = "read_backoff"
)

// AccountBackoff represents an account's scheduled cooldown retry_at state.
type AccountBackoff struct {
	N      int       `json:"n"`
	Until  time.Time `json:"until"`
	Reason string    `json:"reason,omitempty"`
	// Stated: Until is a reset time the tool gave, not a time Odea computed.
	Stated bool `json:"stated,omitempty"`
	// At: when the failure was received; zero on a pause written before it was kept.
	At time.Time `json:"at"`
}

// AccountBackoffDelay computes the exponential cooldown delay for attempt n (1-based).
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

// UsageLimitBackoffDelay computes the cooldown for attempt n (1-based) after a
// usage-limit refusal: 1 h, then 2 h, 4 h, at most 8 h.
func UsageLimitBackoffDelay(n int) time.Duration {
	d := UsageLimitBackoffBase
	for i := 1; i < n; i++ {
		d *= 2
		if d >= UsageLimitBackoffCap {
			return UsageLimitBackoffCap
		}
	}
	return d
}

// BackoffDelayFor picks the curve of a failure: a plan that ran out (usage limit,
// quota, credit) waits hours, anything else (503, overloaded) keeps the short curve.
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

// PauseKeys lists the quotas an account may be paused on, the whole account first.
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

// ActiveAccountBackoff returns, among the running pauses that hold a model of
// these scopes, the one that ends last.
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

// WriteAccountBackoff sets or removes the pause of a quota ("": the whole account).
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

// LiftPausesOnSuccess lifts the account's pause and the quota's. A shared success
// lifts only shared pauses; before its first turn, a trial keeps its pause.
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

// StatedReset returns the reset time a tool gave, only when it lies in the future:
// a zero or past value, or none, is no statement. Odea's own default (see
// OutOfCreditResetsAt) is never passed here.
func StatedReset(reported *time.Time, now time.Time) *time.Time {
	if reported == nil || reported.IsZero() || !reported.UTC().After(now) {
		return nil
	}
	t := reported.UTC()
	return &t
}

// AdvanceAccountBackoff computes the next retry_at cooldown after a failure. The
// curve depends on the reason (BackoffDelayFor) and its counter starts again at 1
// when the kind of failure changes (a usage limit after 503s, or the reverse).
// statedReset is a reset time the tool itself gave: after a usage limit it replaces
// the curve, earlier or later, since the tool knows better; after any other
// failure it only lengthens the wait.
func AdvanceAccountBackoff(prev *AccountBackoff, reason string, now time.Time, statedReset *time.Time) AccountBackoff {
	nowUTC := now.UTC()
	if prev != nil && prev.N > 0 && nowUTC.Before(prev.Until) && isQuotaPause(prev.Reason) == isQuotaPause(reason) {
		out := *prev
		if r := StatedReset(statedReset, nowUTC); r != nil && (isQuotaPause(reason) || r.After(out.Until)) {
			out.Until, out.Stated = *r, true
		}
		return out
	}
	n := 1
	_, window := BackoffDelayFor(reason, 1)
	if prev != nil && prev.N > 0 && nowUTC.Sub(prev.Until) < window &&
		isQuotaPause(prev.Reason) == isQuotaPause(reason) {
		n = prev.N + 1
	}
	delay, _ := BackoffDelayFor(reason, n)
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

// IsFreeFailureTriggeringBackoff reports whether a spawn or turn failure message
// on a free-tier provider reflects quota exhaustion or upstream
// unavailability (a withdrawn model included) that warrants placing the account
// in a retry_at cooldown. A
// gateway refusing for too many concurrent requests (Requesty at a zero
// balance) is such a wait, not a failure. A bare 429 or "rate limit" is one
// busy model and sets nothing aside: the account's other models still answer.
func IsFreeFailureTriggeringBackoff(errText string) bool {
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

// BackoffQuotaWindows shows the quota pauses of a free account as full windows of
// the paused quota, so that everything reading quotas treats it as exhausted. A
// gone model or an unavailable upstream does not. A pause just over is still
// listed: its past reset is what wakes the sessions it held.
func BackoffQuotaWindows(accounts []ToolAccount, now time.Time) []QuotaWindow {
	var out []QuotaWindow
	for _, acc := range accounts {
		if EffectiveAccountBillingTier(acc) != BillingTierFree {
			continue
		}
		for _, quota := range PauseKeys(acc.Capabilities) {
			st := ReadAccountBackoff(acc.Capabilities, quota)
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

// isQuotaPause reports whether a pause comes from an exhausted plan. A limit
// on concurrent requests is a short wait, whatever else its message says.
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
