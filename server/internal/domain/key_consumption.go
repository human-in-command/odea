package domain

import (
	"slices"
	"time"

	"odea/shared/apiv3"
)

type ConsumptionTotals struct {
	Period         ConsumptionPeriod
	Since          time.Time
	Tokens         int64
	CostUSD        *float64
	UnpricedModels []string
}

func ConsumptionPeriods(now time.Time, loc *time.Location) (periods []ConsumptionTotals, since, until time.Time) {
	until = now.UTC().Truncate(time.Minute).Add(time.Minute)
	year, month, day := now.In(LocationOrUTC(loc)).Date()
	periods = []ConsumptionTotals{
		{Period: ConsumptionPeriodToday, Since: time.Date(year, month, day, 0, 0, 0, 0, LocationOrUTC(loc)).UTC()},
		{Period: ConsumptionPeriod7Days, Since: until.Add(-ParseUsageWindow("7d").Span)},
		{Period: ConsumptionPeriod30Days, Since: until.Add(-ParseUsageWindow("30d").Span)},
	}
	since = periods[0].Since
	for _, period := range periods {
		if period.Since.Before(since) {
			since = period.Since
		}
	}
	return periods, since, until
}

func BuildKeyConsumption(sessions []UsageScreenSessionInput, used map[int64]bool, accountID int64, periods []ConsumptionTotals) (KeyConsumptionState, []ConsumptionTotals) {
	if !used[accountID] {
		return KeyConsumptionNeverUsed, []ConsumptionTotals{}
	}
	out := make([]ConsumptionTotals, 0, len(periods))
	for _, period := range periods {
		out = append(out, consumptionSince(sessions, accountID, period))
	}
	return KeyConsumptionMeasured, out
}

func consumptionSince(sessions []UsageScreenSessionInput, accountID int64, out ConsumptionTotals) ConsumptionTotals {
	out.UnpricedModels = []string{}
	measures := make([]apiv3.UsageMeasureTotals, 0, len(sessions))
	var cost float64
	priced := false
	for _, session := range sessions {
		if session.ToolAccountID == nil || *session.ToolAccountID != accountID {
			continue
		}
		minutes := make([]UsageCostMinute, 0, len(session.CostMinutes))
		for _, minute := range session.CostMinutes {
			if !minute.Minute.Before(out.Since) {
				minutes = append(minutes, minute)
			}
		}
		if len(minutes) == 0 {
			continue
		}
		totals := costMinuteMeasures(minutes)
		item := buildUsageAPISessionItem(session, totals, minutes)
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

func costMinuteMeasures(minutes []UsageCostMinute) apiv3.UsageMeasureTotals {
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
	return NewUsageMeasureTotals(input, output, cacheRead, cacheWrite, cacheWriteReported, requests, requestsReported)
}
