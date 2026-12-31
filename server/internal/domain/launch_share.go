package domain

import (
	"math"
	"strings"
	"time"
)

// How launches are shared between subscriptions: the one with the most credit to spend
// before its reset (highest pace) is picked.

// NearlyFull is the filling from which a subscription comes after the others, whatever
// its pace.
const NearlyFull = 90.0

// minPaceTimeLeft is the floor on remaining time before a reset so pace stays finite
// in the last hour of a window.
const minPaceTimeLeft = time.Hour

// ProviderLastLaunch is the date of the last launch on one subscription (or
// provider when AccountID is 0) and model, read from the launches already recorded.
type ProviderLastLaunch struct {
	Provider  string
	AccountID int64
	Model     string
	At        time.Time
}

// LastLaunchByProvider maps each subscription and independent quota to the date
// of its last launch, breaking ties between equal candidates (#2740).
func LastLaunchByProvider(launches []ProviderLastLaunch) map[string]time.Time {
	out := make(map[string]time.Time, len(launches))
	record := func(key string, at time.Time) {
		if key == "" {
			return
		}
		if prev, ok := out[key]; !ok || at.After(prev) {
			out[key] = at
		}
	}
	for _, launch := range launches {
		prov := strings.ToLower(strings.TrimSpace(launch.Provider))
		quota := ""
		if strings.TrimSpace(launch.Model) != "" && !IsToolOwnPick(launch.Model) {
			quota = ResolveModelQuotaPool(prov, "", launch.Model).QuotaKey
		}
		if launch.AccountID > 0 {
			record(quotaFlagKey(SubscriptionKey(launch.AccountID, prov), quota), launch.At)
		}
		if prov != "" {
			record(quotaFlagKey(prov, quota), launch.At)
		}
	}
	return out
}

// Filling is how full an account is: its fullest window that was not reset since it was
// read. A reading holds until then, however old. The second result is false without one.
func (a QuotaAccount) Filling() (float64, bool) {
	best, known := 0.0, false
	keep := func(f float64) {
		if !known || f > best {
			best, known = f, true
		}
	}
	if len(a.Scopes) > 0 && len(a.Quotas) == 0 {
		for _, sub := range a.Scopes {
			if f, ok := sub.Filling(); ok {
				keep(f)
			}
		}
		return best, known
	}
	for _, f := range a.ValidQuotas() {
		keep(f)
	}
	return best, known
}

func (a QuotaAccount) FillingFor(applicable []string) (float64, bool) {
	if len(a.Scopes) == 0 {
		return a.Filling()
	}
	best, known := 0.0, false
	for _, sub := range a.matchedScopes(applicable) {
		if f, ok := sub.Filling(); ok && (!known || f > best) {
			best, known = f, true
		}
	}
	return best, known
}

// windowPaceRank orders quota windows from shortest to longest so a subscription's
// pace comes from its longest applicable window (month/cycle > week > day > 5h).
func windowPaceRank(name string) int {
	switch strings.ToLower(name) {
	case "cycle", "month", "credit_month", "credit":
		return 4
	case "week", "credit_week":
		return 3
	case "day", "credit_day":
		return 2
	case "5h":
		return 1
	default:
		if IsAmountWindow(name) {
			return 4
		}
		return 0
	}
}

func QuotaWindowStart(window string, resetsAt *time.Time) *time.Time {
	if resetsAt == nil || resetsAt.IsZero() {
		return nil
	}
	span := windowLength(window, resetsAt)
	if span <= 0 {
		return nil
	}
	start := resetsAt.UTC().Add(-span)
	return &start
}

// windowLength returns the duration of a quota window ending at resetsAt, or 0 when
// the window name has no known length or needs resetsAt.
func windowLength(name string, resetsAt *time.Time) time.Duration {
	switch strings.ToLower(name) {
	case "5h":
		return 5 * time.Hour
	case "day", "credit_day":
		return 24 * time.Hour
	case "week", "credit_week":
		return 7 * 24 * time.Hour
	case "cycle", "month", "credit_month":
		if resetsAt == nil {
			return 0
		}
		return calendarMonthLength(*resetsAt)
	default:
		return 0
	}
}

// calendarMonthLength is the duration between resetsAt and the same day of the previous
// month (clamped to the previous month's last day when shorter).
func calendarMonthLength(resetsAt time.Time) time.Duration {
	y, m, d := resetsAt.Date()
	pm := m - 1
	py := y
	if pm < time.January {
		pm = time.December
		py--
	}
	lastDay := time.Date(y, m, 0, 0, 0, 0, 0, resetsAt.Location()).Day()
	if d > lastDay {
		d = lastDay
	}
	prev := time.Date(py, pm, d, resetsAt.Hour(), resetsAt.Minute(), resetsAt.Second(), resetsAt.Nanosecond(), resetsAt.Location())
	return resetsAt.Sub(prev)
}

// windowPace computes how much credit a single valid window has left to spend relative
// to the fraction of its window still ahead: 1 is on pace, >1 has credit to spend
// before reset, <1 is going too fast.
func windowPace(name string, used float64, startsAt, resetsAt *time.Time, now time.Time) float64 {
	left := (100.0 - math.Min(used, 100.0)) / 100.0
	if left < 0 {
		left = 0
	}
	length := paceWindowLength(name, startsAt, resetsAt)
	timeLeft := 1.0
	if length > 0 && resetsAt != nil && !now.IsZero() {
		raw := resetsAt.Sub(now).Seconds() / length.Seconds()
		minFrac := minPaceTimeLeft.Seconds() / length.Seconds()
		if minFrac > 1 {
			minFrac = 1
		}
		if raw < minFrac {
			timeLeft = minFrac
		} else if raw < 1 {
			timeLeft = raw
		}
	}
	return left / timeLeft
}

// longestWindowPace returns the pace of the longest valid window in a (the smallest
// pace if several valid windows share the same longest length), together with that
// window's rank.
func (a QuotaAccount) longestWindowPace() (pace float64, rank int, known bool) {
	keep := func(p float64, r int) {
		if !known || r > rank || (r == rank && p < pace) {
			pace, rank, known = p, r, true
		}
	}
	if len(a.Scopes) > 0 && len(a.Quotas) == 0 {
		for _, sub := range a.Scopes {
			if p, r, ok := sub.longestWindowPace(); ok {
				keep(p, r)
			}
		}
		return pace, rank, known
	}
	for win, used := range a.ValidQuotas() {
		var reset *time.Time
		if a.Resets != nil {
			reset = a.Resets[win]
		}
		keep(windowPace(win, used, a.Starts[win], reset, a.Now), windowPaceRank(win))
	}
	return pace, rank, known
}

// Pace is the pace of an account's longest valid window. The second result is false
// without a valid reading.
func (a QuotaAccount) Pace() (float64, bool) {
	p, _, ok := a.longestWindowPace()
	return p, ok
}

func (a QuotaAccount) PaceFor(applicable []string) (float64, bool) {
	if len(a.Scopes) == 0 {
		return a.Pace()
	}
	best, bestRank, known := 0.0, -1, false
	for _, sub := range a.matchedScopes(applicable) {
		if p, r, ok := sub.longestWindowPace(); ok && (!known || r > bestRank || (r == bestRank && p < best)) {
			best, bestRank, known = p, r, true
		}
	}
	return best, known
}

type LaunchPlace struct {
	tier  int
	score float64
}

const (
	tierLosingRoom = iota
	tierLosingUnread
	tierLosingNearlyFull
	tierRoom
	tierUnread
	tierNearlyFull
	tierPaidPerUseRoom
	tierPaidPerUseUnread
	tierPaidPerUseNearlyFull
	tierFull
)

func placedTier(tier int, paidPerUse, creditLost bool) int {
	switch {
	case !paidPerUse || tier == tierFull:
		return tier
	case creditLost:
		return tier + tierLosingRoom - tierRoom
	}
	return tier + tierPaidPerUseRoom - tierRoom
}

// Compare is negative when p is picked before o.
func (p LaunchPlace) Compare(o LaunchPlace) int {
	switch {
	case p.tier != o.tier:
		return p.tier - o.tier
	case p.score > o.score:
		return -1
	case p.score < o.score:
		return 1
	}
	return 0
}

func (a Arbiter) PlaceOf(provider string, scopes []string, accounts map[string]QuotaAccount) LaunchPlace {
	return placeIn(accounts[provider], scopes, a.PaidPerUse[provider], a.CreditLost[provider])
}

func (a Arbiter) placeOfModel(m AvailableModel, accounts map[string]QuotaAccount) LaunchPlace {
	paidPerUse, creditLost := a.flagOfSubscription(a.PaidPerUse, m), a.flagOfSubscription(a.CreditLost, m)
	acc, ok := a.quotaAccountOf(m, accounts)
	if !ok {
		return LaunchPlace{tier: placedTier(tierUnread, paidPerUse, creditLost)}
	}
	return placeIn(acc, a.scopesOf(m), paidPerUse, creditLost)
}

func placeIn(acc QuotaAccount, scopes []string, paidPerUse, creditLost bool) LaunchPlace {
	filling, known := acc.FillingFor(scopes)
	if !known {
		return LaunchPlace{tier: placedTier(tierUnread, paidPerUse, creditLost)}
	}
	pace, _ := acc.PaceFor(scopes)
	tier := tierRoom
	switch {
	case filling >= SaturationThreshold:
		tier = tierFull
	case filling >= NearlyFull:
		tier = tierNearlyFull
	}
	return LaunchPlace{tier: placedTier(tier, paidPerUse, creditLost), score: pace}
}

func (a Arbiter) paidPerUseOf(m AvailableModel) bool {
	return a.flagOfSubscription(a.PaidPerUse, m)
}

func (a Arbiter) flagOfSubscription(flags map[string]bool, m AvailableModel) bool {
	if held, ok := flags[m.DecisionKey()]; ok {
		return held
	}
	return m.ToolAccountID == 0 && flags[canonicalProvider(m.Account)]
}

// fillingOfModel is nil without a reading.
func (a Arbiter) fillingOfModel(m AvailableModel, accounts map[string]QuotaAccount) *float64 {
	acc, ok := a.quotaAccountOf(m, accounts)
	if !ok {
		return nil
	}
	f, known := acc.FillingFor(a.scopesOf(m))
	if !known {
		return nil
	}
	return &f
}

// paceOfModel is nil without a reading.
func (a Arbiter) paceOfModel(m AvailableModel, accounts map[string]QuotaAccount) *float64 {
	acc, ok := a.quotaAccountOf(m, accounts)
	if !ok {
		return nil
	}
	p, known := acc.PaceFor(a.scopesOf(m))
	if !known {
		return nil
	}
	return &p
}
