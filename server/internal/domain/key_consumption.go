package domain

import (
	"slices"
	"time"

	"odea/shared/apiv3"
)

type ConsumptionPeriod string

const (
	ConsumptionPeriodToday  ConsumptionPeriod = "today"
	ConsumptionPeriod7Days  ConsumptionPeriod = "7d"
	ConsumptionPeriod30Days ConsumptionPeriod = "30d"
)

type KeyConsumptionState string

const (
	KeyConsumptionMeasured   KeyConsumptionState = "measured"
	KeyConsumptionNeverUsed  KeyConsumptionState = "never_used"
	KeyConsumptionUnreadable KeyConsumptionState = "unreadable"
)

func AllKeyConsumptionStates() []KeyConsumptionState {
	return []KeyConsumptionState{KeyConsumptionMeasured, KeyConsumptionNeverUsed, KeyConsumptionUnreadable}
}

type KeyUsageSession struct {
	ToolAccountID      int64
	Tool               string
	Provider           string
	Model              *string
	BillingTier        apiv3.BillingTier
	CacheWriteReported *bool
	RequestsReported   *bool
	Minutes            []UsageCostMinute
}

type KeyUsage struct {
	Sessions []KeyUsageSession
	Used     map[int64]bool
}

type ConsumptionTotals struct {
	Period         ConsumptionPeriod
	Tokens         int64
	CostUSD        *float64
	UnpricedModels []string
}

type KeyConsumption struct {
	State   KeyConsumptionState
	Periods []ConsumptionTotals
}

type ConsumptionRange struct {
	Period ConsumptionPeriod
	Since  time.Time
}

func ConsumptionRanges(now time.Time, loc *time.Location) (ranges []ConsumptionRange, until time.Time) {
	until = now.UTC().Truncate(time.Minute).Add(time.Minute)
	year, month, day := now.In(LocationOrUTC(loc)).Date()
	return []ConsumptionRange{
		{ConsumptionPeriodToday, time.Date(year, month, day, 0, 0, 0, 0, LocationOrUTC(loc)).UTC()},
		{ConsumptionPeriod7Days, until.Add(-ParseUsageWindow("7d").Span)},
		{ConsumptionPeriod30Days, until.Add(-ParseUsageWindow("30d").Span)},
	}, until
}

func BuildKeyConsumption(usage KeyUsage, accountID int64, ranges []ConsumptionRange) KeyConsumption {
	if !usage.Used[accountID] {
		return KeyConsumption{State: KeyConsumptionNeverUsed, Periods: []ConsumptionTotals{}}
	}
	out := KeyConsumption{State: KeyConsumptionMeasured, Periods: make([]ConsumptionTotals, 0, len(ranges))}
	for _, span := range ranges {
		out.Periods = append(out.Periods, consumptionSince(usage.Sessions, accountID, span))
	}
	return out
}

func consumptionSince(sessions []KeyUsageSession, accountID int64, span ConsumptionRange) ConsumptionTotals {
	out := ConsumptionTotals{Period: span.Period, UnpricedModels: []string{}}
	measures := make([]apiv3.UsageMeasureTotals, 0, len(sessions))
	var cost float64
	priced := false
	for _, session := range sessions {
		if session.ToolAccountID != accountID {
			continue
		}
		minutes := make([]UsageCostMinute, 0, len(session.Minutes))
		for _, minute := range session.Minutes {
			if !minute.Minute.Before(span.Since) {
				minutes = append(minutes, minute)
			}
		}
		if len(minutes) == 0 {
			continue
		}
		totals := keySessionMeasures(session, minutes)
		item := buildUsageAPISessionItem(UsageScreenSessionInput{
			Tool: session.Tool, Provider: session.Provider, Model: session.Model, BillingTier: &session.BillingTier,
		}, totals, minutes)
		measures = append(measures, item.Measures)
		switch {
		case item.EstimatedCostUSD != nil:
			cost += *item.EstimatedCostUSD
			priced = true
		case measureTotalTokens(totals) > 0:
			model := ptrStrOrEmpty(session.Model)
			if !slices.Contains(out.UnpricedModels, model) {
				out.UnpricedModels = append(out.UnpricedModels, model)
			}
		}
	}
	out.Tokens = measureTotalTokens(SumUsageMeasures(measures))
	slices.Sort(out.UnpricedModels)
	if priced || out.Tokens == 0 {
		out.CostUSD = &cost
	}
	return out
}

func keySessionMeasures(session KeyUsageSession, minutes []UsageCostMinute) apiv3.UsageMeasureTotals {
	var input, output, cacheRead, cacheWrite, requests int64
	cacheWriteReported, requestsReported := false, false
	for _, minute := range minutes {
		input += minute.Input
		output += minute.Output
		cacheRead += minute.CacheRead
		cacheWrite += minute.CacheWrite
		requests += minute.Requests
		cacheWriteReported = cacheWriteReported || minute.CacheWriteReported
		requestsReported = requestsReported || minute.RequestsReported
	}
	if session.CacheWriteReported != nil {
		cacheWriteReported = *session.CacheWriteReported
	}
	if session.RequestsReported != nil {
		requestsReported = *session.RequestsReported
	}
	return NewUsageMeasureTotals(input, output, cacheRead, cacheWrite, cacheWriteReported, requests, requestsReported)
}
