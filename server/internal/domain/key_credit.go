package domain

import (
	"math"
	"slices"
	"strings"
	"time"
)

const renewalDateLayout = "2006-01-02"

const QuotaSourceEstimate = "estimate"

func validRenewalDate(date string) bool {
	_, err := time.Parse(renewalDateLayout, date)
	return err == nil
}

func StatesMonthlyCredit(acc ToolAccount) bool {
	return LosesUnusedCredit(acc) && acc.CreditPerMonthUSD > 0 && validRenewalDate(acc.CreditRenewsOn)
}

func PaidKeysClosedTo(accounts []ToolAccount, heldID int64) []TriedAttempt {
	if !slices.ContainsFunc(accounts, func(acc ToolAccount) bool { return acc.ID == heldID && StatesMonthlyCredit(acc) }) {
		return nil
	}
	var closed []TriedAttempt
	for _, acc := range accounts {
		if acc.ID != heldID && IsPaidPerUse(acc) {
			closed = append(closed, TriedAttempt{Account: acc.ID})
		}
	}
	return closed
}

func CreditPeriod(renewsOn string, now time.Time, loc *time.Location) (start, end time.Time, ok bool) {
	stated, err := time.Parse(renewalDateLayout, renewsOn)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	zone := LocationOrUTC(loc)
	year, month, _ := now.In(zone).Date()
	renewal := func(offset time.Month) time.Time {
		first := time.Date(year, month+offset, 1, 0, 0, 0, 0, zone)
		lastDay := first.AddDate(0, 1, -1).Day()
		return first.AddDate(0, 0, min(stated.Day(), lastDay)-1)
	}
	if now.Before(renewal(0)) {
		return renewal(-1).UTC(), renewal(0).UTC(), true
	}
	return renewal(0).UTC(), renewal(1).UTC(), true
}

func KeyCreditSpend(accounts []ToolAccount, now time.Time, loc *time.Location) (accountIDs []int64, since time.Time) {
	for _, acc := range accounts {
		if !StatesMonthlyCredit(acc) {
			continue
		}
		start, _, _ := CreditPeriod(acc.CreditRenewsOn, now, loc)
		if len(accountIDs) == 0 || start.Before(since) {
			since = start
		}
		accountIDs = append(accountIDs, acc.ID)
	}
	return accountIDs, since
}

func KeyCreditWindow(acc ToolAccount, sessions []UsageScreenSessionInput, now time.Time, loc *time.Location) (QuotaWindow, bool) {
	if !StatesMonthlyCredit(acc) {
		return QuotaWindow{}, false
	}
	start, end, _ := CreditPeriod(acc.CreditRenewsOn, now, loc)
	spent := consumptionSince(sessions, acc.ID, ConsumptionTotals{Since: start})
	if spent.CostUSD == nil {
		return QuotaWindow{}, false
	}
	limit, used := acc.CreditPerMonthUSD, *spent.CostUSD
	share := math.Min(used/limit*100, 100)
	return QuotaWindow{
		ToolAccountID: acc.ID, WindowName: "credit", Utilization: &share, Used: &used, Limit: &limit,
		StartsAt: &start, ResetsAt: &end, MeasuredAt: now, Source: QuotaSourceEstimate,
	}, true
}

func AtLeastMeasured(estimate QuotaWindow, windows []QuotaWindow, now time.Time) QuotaWindow {
	for _, measure := range windows {
		if measure.ToolAccountID != estimate.ToolAccountID || !strings.EqualFold(measure.WindowName, estimate.WindowName) ||
			measure.Scope != estimate.Scope || (measure.ResetsAt != nil && !measure.ResetsAt.After(now)) {
			continue
		}
		reading, measured := readLaunchWindow(measure, now)
		if measured && reading.share > *estimate.Utilization {
			share, used := reading.share, *estimate.Limit*reading.share/100
			estimate.Utilization, estimate.Used = &share, &used
		}
	}
	return estimate
}

const renewingKeyBackoffCap = 24 * time.Hour

func renewingKeyDelayFor(reason string, n int) (delay, resetWindow time.Duration) {
	if isQuotaPause(reason) {
		return usageLimitDelayUpTo(n, renewingKeyBackoffCap), renewingKeyBackoffCap
	}
	return BackoffDelayFor(reason, n)
}

func AdvancePause(acc ToolAccount, prev *AccountBackoff, reason string, now time.Time, statedReset *time.Time, loc *time.Location) AccountBackoff {
	if !StatesMonthlyCredit(acc) {
		return AdvanceAccountBackoff(prev, reason, now, statedReset)
	}
	if start, _, ok := CreditPeriod(acc.CreditRenewsOn, now, loc); ok && prev != nil && prev.At.Before(start) && !now.Before(prev.Until) {
		prev = nil
	}
	return PauseBeforeRenewal(acc, advanceBackoff(renewingKeyDelayFor, prev, reason, now, statedReset), now, loc)
}

func PauseBeforeRenewal(acc ToolAccount, pause AccountBackoff, now time.Time, loc *time.Location) AccountBackoff {
	if pause.Stated || !StatesMonthlyCredit(acc) || !isQuotaPause(pause.Reason) {
		return pause
	}
	if _, renewal, ok := CreditPeriod(acc.CreditRenewsOn, now, loc); ok && renewal.Before(pause.Until) {
		pause.Until = renewal
	}
	return pause
}

const keyUsageRetentionDays = 32

type KeyUsageRetention struct {
	Since            time.Time
	PromptThresholds []int64
}

func KeyUsageRetentionAt(now time.Time) KeyUsageRetention {
	return KeyUsageRetention{Since: now.AddDate(0, 0, -keyUsageRetentionDays), PromptThresholds: ActiveModelCatalog().promptThresholds()}
}

func (c *ModelCatalog) promptThresholds() []int64 {
	thresholds := []int64{}
	add := func(pricing *ModelPricingSpec) {
		if pricing == nil {
			return
		}
		for _, tier := range pricing.PromptTiers {
			thresholds = append(thresholds, int64(tier.AboveTokens))
		}
	}
	for _, model := range c.Models {
		add(model.Pricing)
	}
	for _, family := range c.Families {
		add(family.DefaultPricing)
	}
	slices.Sort(thresholds)
	return slices.Compact(thresholds)
}
