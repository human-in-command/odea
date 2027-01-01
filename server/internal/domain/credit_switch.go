package domain

import (
	"slices"
	"strings"
	"time"
)

// A switch costs a handoff and a full context reload, and moves the load it reacts to:
// the rule only acts when the session cannot go on at all.
const (
	CreditMeasureMaxAge = time.Hour

	CreditWaitingWindow = time.Hour

	// The gap with WallThreshold prevents sessions from going back and forth between two nearly exhausted subscriptions.
	CreditTargetMaxUtilization = 70.0

	// Leaving margin prevents a burst of relays from exhausting a nearly full target in turn.
	CreditTargetMaxUtilizationOnLaunchFailures = 85.0

	CreditTargetCooldown = 5 * time.Minute

	CreditResumeThreshold = 95.0

	CreditResetWakeDelay = 30 * time.Second

	CreditRefusalRearmDelay = 5 * time.Minute

	LaunchFailureWindow = time.Hour

	LaunchFailureThreshold = 3

	HandoffParamCreditSwitch = "credit_switch"
)

type UnavailableCause string

const (
	UnavailableCauseExhausted      UnavailableCause = "exhausted"
	UnavailableCauseSuspended      UnavailableCause = "suspended"
	UnavailableCauseLaunchFailures UnavailableCause = "launch_failures"
	UnavailableCauseNoteExpired    UnavailableCause = "note_deadline_expired"
	UnavailableCauseTurnCut        UnavailableCause = "turn_cut"
)

func (c UnavailableCause) Label() string {
	switch c {
	case UnavailableCauseSuspended:
		return "subscription suspended by the human"
	case UnavailableCauseExhausted:
		return "subscription credit exhausted"
	case UnavailableCauseLaunchFailures:
		return "repeated launch failures"
	case UnavailableCauseTurnCut:
		return "turn cut by a usage limit"
	case UnavailableCauseNoteExpired:
		return "predecessor did not deposit a handoff note before the deadline"
	default:
		return "subscription unavailable"
	}
}

type ProviderLaunchOutcome struct {
	Provider   string
	AccountID  int64
	Succeeded  bool
	FinishedAt time.Time
}

func ProviderRepeatedLaunchFailures(outcomes []ProviderLaunchOutcome, now time.Time) map[string]time.Time {
	byProv := make(map[string][]ProviderLaunchOutcome)
	for _, o := range outcomes {
		if prov := canonicalProvider(o.Provider); prov != "" {
			byProv[prov] = append(byProv[prov], o)
		}
	}
	return repeatedLaunchFailures(byProv, now)
}

func creditMeasureFresh(w QuotaWindow, now time.Time) bool {
	return !w.MeasuredAt.IsZero() && now.Sub(w.MeasuredAt) <= CreditMeasureMaxAge
}

func CreditExhausted(windows []QuotaWindow, scopes []string, now time.Time) *QuotaWindow {
	var worst *QuotaWindow
	for _, w := range filterWindowsByScopes(windows, scopes) {
		if !WindowEnabled(w, now) || !creditMeasureFresh(w, now) || *w.Utilization < WallThreshold {
			continue
		}
		if worst == nil || *w.Utilization > *worst.Utilization {
			blocking := w
			worst = &blocking
		}
	}
	return worst
}

func CreditHasRoom(windows []QuotaWindow, scopes []string, now time.Time) bool {
	return CreditHasRoomForCause(windows, scopes, UnavailableCauseExhausted, now)
}

func splitWindowsByAccount(windows []QuotaWindow) [][]QuotaWindow {
	var order []int64
	byAcc := make(map[int64][]QuotaWindow)
	for _, w := range windows {
		if w.ToolAccountID <= 0 {
			continue
		}
		if _, seen := byAcc[w.ToolAccountID]; !seen {
			order = append(order, w.ToolAccountID)
		}
		byAcc[w.ToolAccountID] = append(byAcc[w.ToolAccountID], w)
	}
	if len(order) <= 1 {
		return nil
	}
	groups := make([][]QuotaWindow, 0, len(order))
	for _, id := range order {
		groups = append(groups, byAcc[id])
	}
	return groups
}

func CreditHasRoomForCause(windows []QuotaWindow, scopes []string, cause UnavailableCause, now time.Time) bool {
	if groups := splitWindowsByAccount(windows); len(groups) > 0 {
		for _, g := range groups {
			if singleAccountHasRoomForCause(g, scopes, cause, now) {
				return true
			}
		}
		return false
	}
	return singleAccountHasRoomForCause(windows, scopes, cause, now)
}

func singleAccountHasRoomForCause(windows []QuotaWindow, scopes []string, cause UnavailableCause, now time.Time) bool {
	measured := false
	for _, w := range filterWindowsByScopes(windows, scopes) {
		if w.Utilization == nil {
			continue
		}
		if w.ResetsAt != nil && !w.ResetsAt.After(now) {
			continue
		}
		if !creditMeasureFresh(w, now) {
			return false
		}
		switch cause {
		case UnavailableCauseExhausted, UnavailableCauseTurnCut:
			if *w.Utilization > CreditTargetMaxUtilization {
				return false
			}
		case UnavailableCauseLaunchFailures:
			if *w.Utilization > CreditTargetMaxUtilizationOnLaunchFailures {
				return false
			}
		default:
			if *w.Utilization >= WallThreshold {
				return false
			}
		}
		measured = true
	}
	return measured
}

type RecentCreditSwitch struct {
	TargetProvider  string
	TargetAccountID int64
	SwitchedAt      time.Time
}

func LatestCreditSwitchByProvider(switches []RecentCreditSwitch, now time.Time) map[string]time.Time {
	out := make(map[string]time.Time)
	cutoff := now.Add(-CreditTargetCooldown)
	record := func(key string, at time.Time) {
		if key == "" {
			return
		}
		if prev, ok := out[key]; !ok || at.After(prev) {
			out[key] = at
		}
	}
	for _, sw := range switches {
		prov := strings.ToLower(strings.TrimSpace(sw.TargetProvider))
		if (prov == "" && sw.TargetAccountID <= 0) || sw.SwitchedAt.IsZero() || sw.SwitchedAt.After(now) || !sw.SwitchedAt.After(cutoff) {
			continue
		}
		if sw.TargetAccountID > 0 {
			record(SubscriptionKey(sw.TargetAccountID, prov), sw.SwitchedAt)
		} else if prov != "" {
			record(prov, sw.SwitchedAt)
		}
	}
	return out
}

func CreditTargetReady(windows []QuotaWindow, scopes []string, lastSwitchAt time.Time, now time.Time) bool {
	if lastSwitchAt.IsZero() || !now.Before(lastSwitchAt.Add(CreditTargetCooldown)) {
		return true
	}
	if groups := splitWindowsByAccount(windows); len(groups) > 0 {
		for _, g := range groups {
			if singleAccountTargetReady(g, scopes, lastSwitchAt, now) {
				return true
			}
		}
		return false
	}
	return singleAccountTargetReady(windows, scopes, lastSwitchAt, now)
}

func singleAccountTargetReady(windows []QuotaWindow, scopes []string, lastSwitchAt time.Time, now time.Time) bool {
	measured := false
	for _, w := range filterWindowsByScopes(windows, scopes) {
		if w.Utilization == nil {
			continue
		}
		if w.ResetsAt != nil && !w.ResetsAt.After(now) {
			continue
		}
		if !w.MeasuredAt.After(lastSwitchAt) || !creditMeasureFresh(w, now) {
			return false
		}
		if *w.Utilization > CreditTargetMaxUtilization {
			return false
		}
		measured = true
	}
	return measured
}

type CreditSwitchAction string

const (
	CreditSwitchActionSwitch CreditSwitchAction = "switch"
	CreditSwitchActionPause  CreditSwitchAction = "pause"
)

func DecideCreditSwitchAction(h CreditSwitchHistory, target *ArbitrationChoice, now time.Time) CreditSwitchAction {
	if target == nil || !CreditSwitchAllowed(h, now) {
		return CreditSwitchActionPause
	}
	return CreditSwitchActionSwitch
}

func QuotaDroppedBelowResume(prev, updated []QuotaWindow) bool {
	type key struct {
		accountID int64
		scope     string
		window    string
	}
	wasExhausted := make(map[key]bool)
	for _, w := range prev {
		if w.Utilization != nil && *w.Utilization >= WallThreshold {
			wasExhausted[key{
				accountID: w.ToolAccountID,
				scope:     strings.ToLower(strings.TrimSpace(w.Scope)),
				window:    w.WindowName,
			}] = true
		}
	}
	if len(wasExhausted) == 0 {
		return false
	}
	for _, w := range updated {
		if w.Utilization == nil || *w.Utilization >= CreditResumeThreshold {
			continue
		}
		k := key{
			accountID: w.ToolAccountID,
			scope:     strings.ToLower(strings.TrimSpace(w.Scope)),
			window:    w.WindowName,
		}
		if wasExhausted[k] {
			return true
		}
	}
	return false
}

func CreditResetDueForWake(w QuotaWindow, now time.Time) bool {
	if w.Utilization == nil || *w.Utilization < WallThreshold || w.ResetsAt == nil {
		return false
	}
	if !w.MeasuredAt.IsZero() && !w.MeasuredAt.Before(*w.ResetsAt) {
		return false
	}
	wakeAt := w.ResetsAt.Add(CreditResetWakeDelay)
	if now.Before(wakeAt) {
		return false
	}
	return now.Sub(*w.ResetsAt) <= CreditMeasureMaxAge
}

func CreditResetDueForWakeWindow(windows []QuotaWindow, scopes []string, now time.Time) *QuotaWindow {
	var latest *QuotaWindow
	for _, w := range filterWindowsByScopes(windows, scopes) {
		if !CreditResetDueForWake(w, now) {
			continue
		}
		if latest == nil || w.ResetsAt.After(*latest.ResetsAt) {
			cp := w
			latest = &cp
		}
	}
	return latest
}

func OutOfCreditResetsAt(reported *time.Time, now time.Time) time.Time {
	floor := now.UTC().Add(CreditRefusalRearmDelay)
	if reported != nil && !reported.IsZero() && reported.UTC().After(floor) {
		return reported.UTC()
	}
	return floor
}

func MessageAwaitsSession(waitingSince *time.Time, now time.Time) bool {
	return waitingSince != nil && !waitingSince.After(now) && now.Sub(*waitingSince) <= CreditWaitingWindow
}

type CreditSwitchHistory struct {
	LaunchedByAgora bool
	AlreadyRelayed  bool
	// At the breaker threshold the session receives no further automatic relay, credit switches included.
	AbandonedAutoCount int
	LastAbandonedAt    *time.Time
}

// A lineage may be switched again and again: what prevents going back and forth is the accounts it left in the last day,
// which are no target (LeftAccountsTried).
func CreditSwitchAllowed(h CreditSwitchHistory, now time.Time) bool {
	if !h.LaunchedByAgora || h.AlreadyRelayed ||
		AutoHandoffBreakerTripped(h.AbandonedAutoCount) {
		return false
	}
	return h.LastAbandonedAt == nil || !now.Before(h.LastAbandonedAt.Add(time.Hour))
}

// The same work relaunched in the same thread and role after the blocked session started (#1007) ends that session, not relays it.
// Only a session that never wrote and never finished a turn is ended this way; one with real work is left alone.
// Only a later launch still alive counts.
func DuplicateRelaunch(laterAliveLaunches int, neverWorked bool) bool {
	return neverWorked && laterAliveLaunches > 0
}

func (a Arbiter) ChooseCreditSwitchTarget(
	available []AvailableModel,
	accounts map[string]QuotaAccount,
	windowsByProvider map[string][]QuotaWindow,
	lastSwitchByProvider map[string]time.Time,
	rank int,
	cause UnavailableCause,
	now time.Time,
) *ArbitrationChoice {
	level := LevelOfRank(rank)
	if level == 0 || level == MaxRank {
		return nil
	}
	var withRoom []AvailableModel
	inCooldown := make(map[int]bool)
	readyOfTier := make(map[BillingTier]bool)
	tierOfCandidate := make(map[int]BillingTier)
	var notYetFull []AvailableModel
	for _, m := range available {
		scopes := a.scopesOf(m)
		key := m.DecisionKey()
		windows := windowsByProvider[key]
		if len(windows) == 0 && m.ToolAccountID == 0 {
			windows = windowsByProvider[m.Account]
		}
		tier := a.tierOf(m)
		// A local, free or unreadable subscription with no measure is accepted:
		// a refusal is what tells it ran out. Pause and repeated failures are already
		// out of the candidates (Arbiter.keepsOut, the failing providers).
		unmeasured := (tier == BillingTierLocal || tier == BillingTierFree || a.hasFlag(a.Unreadable, m)) &&
			!hasLiveWindow(windows, scopes, now)
		if !unmeasured && !CreditHasRoomForCause(windows, scopes, cause, now) {
			if tier == BillingTierPaid && !a.paidPerUseOf(m) && creditNotYetFull(windows, scopes, now) {
				notYetFull = append(notYetFull, m)
			}
			continue
		}
		lastSwitch := lastSwitchByProvider[key]
		if m.ToolAccountID > 0 {
			if provSwitch := lastSwitchByProvider[canonicalProvider(m.Account)]; provSwitch.After(lastSwitch) {
				lastSwitch = provSwitch
			}
		}
		ready := CreditTargetReady(windows, scopes, lastSwitch, now)
		if tier == BillingTierPaid && !ready {
			if !a.paidPerUseOf(m) && creditNotYetFull(windows, scopes, now) {
				notYetFull = append(notYetFull, m)
			}
			continue
		}
		idx := len(withRoom)
		withRoom = append(withRoom, m)
		tierOfCandidate[idx] = tier
		if !ready {
			inCooldown[idx] = true
		} else {
			readyOfTier[tier] = true
		}
	}
	// A free or local subscription in cooldown is never replaced by a paid one.
	var kept []AvailableModel
	for i, m := range withRoom {
		if inCooldown[i] && readyOfTier[tierOfCandidate[i]] {
			continue
		}
		kept = append(kept, m)
	}
	withRoom = kept
	if slices.ContainsFunc(withRoom, a.paidPerUseOf) {
		withRoom = append(withRoom, notYetFull...)
	}
	return a.Choose(withRoom, accounts, level, nil)
}

func creditNotYetFull(windows []QuotaWindow, scopes []string, now time.Time) bool {
	groups := splitWindowsByAccount(windows)
	if len(groups) == 0 {
		groups = append(groups, windows)
	}
	return slices.ContainsFunc(groups, func(group []QuotaWindow) bool {
		measured := false
		for _, window := range filterWindowsByScopes(group, scopes) {
			if window.Utilization == nil || window.ResetsAt != nil && !window.ResetsAt.After(now) {
				continue
			}
			if !creditMeasureFresh(window, now) || *window.Utilization >= SaturationThreshold {
				return false
			}
			measured = true
		}
		return measured
	})
}

func hasLiveWindow(windows []QuotaWindow, scopes []string, now time.Time) bool {
	for _, w := range filterWindowsByScopes(windows, scopes) {
		if w.Utilization != nil && (w.ResetsAt == nil || w.ResetsAt.After(now)) {
			return true
		}
	}
	return false
}
