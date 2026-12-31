package domain

import (
	"slices"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestKeyConsumption(t *testing.T) {
	now := time.Date(2026, 6, 20, 12, 0, 30, 0, time.UTC)
	paris := time.FixedZone("east", 2*3600)
	ranges, until := ConsumptionRanges(now, paris)
	if want := time.Date(2026, 6, 19, 22, 0, 0, 0, time.UTC); !ranges[0].Since.Equal(want) {
		t.Fatalf("today starts at %s, want %s", ranges[0].Since, want)
	}
	if !ranges[2].Since.Equal(until.Add(-30 * 24 * time.Hour)) {
		t.Fatalf("30 days start at %s, until %s", ranges[2].Since, until)
	}

	known, unknown := "claude-sonnet-5-5", "mystery-model-9"
	minute := func(age time.Duration) UsageCostMinute {
		return UsageCostMinute{Minute: now.Add(-age).Truncate(time.Minute), Input: 1000, Output: 200, CacheRead: 5000, CacheWrite: 300, CacheWriteReported: true}
	}
	session := func(account int64, model *string, ages ...time.Duration) KeyUsageSession {
		out := KeyUsageSession{ToolAccountID: account, Tool: "pi", Provider: "anthropic", Model: model, BillingTier: apiv3.BillingTierPaid}
		for _, age := range ages {
			out.Minutes = append(out.Minutes, minute(age))
		}
		return out
	}
	usage := KeyUsage{Used: map[int64]bool{1: true, 2: true}, Sessions: []KeyUsageSession{
		session(1, &known, time.Minute, 3*24*time.Hour, 20*24*time.Hour),
		session(1, &unknown, 3*24*time.Hour),
		session(2, &unknown, time.Minute),
	}}

	got := BuildKeyConsumption(usage, 1, ranges)
	if got.State != KeyConsumptionMeasured || len(got.Periods) != 3 {
		t.Fatalf("consumption = %+v", got)
	}
	for i, want := range []int64{6500, 19500, 26000} {
		if got.Periods[i].Tokens != want {
			t.Fatalf("%s tokens = %d, want %d", got.Periods[i].Period, got.Periods[i].Tokens, want)
		}
	}
	if len(got.Periods[0].UnpricedModels) != 0 || !slices.Equal(got.Periods[1].UnpricedModels, []string{unknown}) {
		t.Fatalf("unpriced = %+v", got.Periods)
	}
	screen := ComputeSessionCostUSD(SessionCostInput{Tool: "pi", Provider: "anthropic", Model: known, BillingTier: apiv3.BillingTierPaid, Minutes: []UsageCostMinute{minute(time.Minute)}})
	if screen == nil || got.Periods[0].CostUSD == nil || *got.Periods[0].CostUSD != *screen {
		t.Fatalf("today cost = %v, screen %v", got.Periods[0].CostUSD, screen)
	}

	if only := BuildKeyConsumption(usage, 2, ranges).Periods[0]; only.CostUSD != nil || only.Tokens != 6500 {
		t.Fatalf("a model without price = %+v, want no cost", only)
	}
	usage.Sessions = nil
	if idle := BuildKeyConsumption(usage, 1, ranges).Periods[0]; idle.CostUSD == nil || *idle.CostUSD != 0 || idle.Tokens != 0 {
		t.Fatalf("a used key with nothing today = %+v, want zero", idle)
	}
	if never := BuildKeyConsumption(usage, 3, ranges); never.State != KeyConsumptionNeverUsed || len(never.Periods) != 0 {
		t.Fatalf("an unused key = %+v", never)
	}
}
