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
	ranges, _, until := ConsumptionPeriods(now, paris)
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
	tier := apiv3.BillingTierPaid
	session := func(account int64, model *string, ages ...time.Duration) UsageScreenSessionInput {
		out := UsageScreenSessionInput{ToolAccountID: &account, Tool: "pi", Provider: "anthropic", Model: model, BillingTier: &tier}
		for _, age := range ages {
			out.CostMinutes = append(out.CostMinutes, minute(age))
		}
		return out
	}
	used := map[int64]bool{1: true, 2: true}
	sessions := []UsageScreenSessionInput{
		session(1, &known, time.Minute, 3*24*time.Hour, 20*24*time.Hour),
		session(1, &unknown, 3*24*time.Hour),
		session(2, &unknown, time.Minute),
	}

	state, got := BuildKeyConsumption(sessions, used, 1, ranges)
	if state != KeyConsumptionMeasured || len(got) != 3 {
		t.Fatalf("consumption = %s %+v", state, got)
	}
	for i, want := range []int64{6500, 19500, 26000} {
		if got[i].Tokens != want {
			t.Fatalf("%s tokens = %d, want %d", got[i].Period, got[i].Tokens, want)
		}
	}
	if len(got[0].UnpricedModels) != 0 || !slices.Equal(got[1].UnpricedModels, []string{unknown}) {
		t.Fatalf("unpriced = %+v", got)
	}
	screen := ComputeSessionCostUSD(SessionCostInput{Tool: "pi", Provider: "anthropic", Model: known, BillingTier: apiv3.BillingTierPaid, Minutes: []UsageCostMinute{minute(time.Minute)}})
	if screen == nil || got[0].CostUSD == nil || *got[0].CostUSD != *screen {
		t.Fatalf("today cost = %v, screen %v", got[0].CostUSD, screen)
	}

	if _, only := BuildKeyConsumption(sessions, used, 2, ranges); only[0].CostUSD != nil || only[0].Tokens != 6500 {
		t.Fatalf("a model without price = %+v, want no cost", only[0])
	}
	if _, idle := BuildKeyConsumption(nil, used, 1, ranges); idle[0].CostUSD == nil || *idle[0].CostUSD != 0 || idle[0].Tokens != 0 {
		t.Fatalf("a used key with nothing today = %+v, want zero", idle[0])
	}
	if state, never := BuildKeyConsumption(nil, used, 3, ranges); state != KeyConsumptionNeverUsed || len(never) != 0 {
		t.Fatalf("an unused key = %s %+v", state, never)
	}
}
