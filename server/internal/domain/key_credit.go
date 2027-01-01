package domain

import (
	"math"
	"time"
)

const renewalDateLayout = "2006-01-02"

// QuotaSourceEstimate marks a window computed at read time, never stored as a provider's reading.
const QuotaSourceEstimate = "estimate"

func validRenewalDate(date string) bool {
	_, err := time.Parse(renewalDateLayout, date)
	return err == nil
}

func statesMonthlyCredit(acc ToolAccount) bool {
	return LosesUnusedCredit(acc) && acc.CreditPerMonthUSD > 0 && validRenewalDate(acc.CreditRenewsOn)
}

// CreditPeriod is the month of credit holding now. Each renewal keeps the stated day,
// brought back to the end of a shorter month, so that a 31st is not lost after February.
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

// KeyCreditSpend says what spending to read, so that an owner who states no monthly
// credit costs no read at all.
func KeyCreditSpend(accounts []ToolAccount, now time.Time, loc *time.Location) (accountIDs []int64, since time.Time) {
	for _, acc := range accounts {
		if !statesMonthlyCredit(acc) {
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

// KeyCreditWindow is the credit a key has used in its period, read as any amount credit.
// None when a fact is missing or no model used has a known price: never zero by default.
func KeyCreditWindow(acc ToolAccount, sessions []UsageScreenSessionInput, now time.Time, loc *time.Location) (QuotaWindow, bool) {
	if !statesMonthlyCredit(acc) {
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
