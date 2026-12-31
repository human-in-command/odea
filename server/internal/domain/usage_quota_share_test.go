package domain

import (
	"math"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestExtendedUsageWindowsAndCustomWindow(t *testing.T) {
	t.Parallel()
	if w := ParseUsageWindow("30d"); w.Name != "30d" || w.Bars() != 60 {
		t.Fatalf("ParseUsageWindow(30d) = %+v (bars=%d), want 60", w, w.Bars())
	}
	if w := ParseUsageWindow("90d"); w.Name != "90d" || w.Bars() != 90 {
		t.Fatalf("ParseUsageWindow(90d) = %+v (bars=%d), want 90", w, w.Bars())
	}

	base := time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	custom := BuildCustomUsageWindow("custom", base, base.Add(12*time.Hour))
	if custom.Name != "custom" || custom.Bars() < 12 || custom.Bars() > 96 {
		t.Fatalf("BuildCustomUsageWindow(12h) = %+v (bars=%d)", custom, custom.Bars())
	}

	oldest := base.Add(-45 * 24 * time.Hour)
	since, allWin := BuildAllUsageWindow(&oldest, base)
	if !since.Equal(oldest) || allWin.Name != "all" || allWin.Bars() > 96 {
		t.Fatalf("BuildAllUsageWindow(45d) = since=%v win=%+v bars=%d", since, allWin, allWin.Bars())
	}
}

func TestComputePositiveQuotaDeltaHandlesResetsAndDrops(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	r1 := t0.Add(24 * time.Hour)
	r2 := t0.Add(48 * time.Hour)

	samples := []QuotaHistorySample{
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "week", Utilization: 30, ResetsAt: &r1, MeasuredAt: t0},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "week", Utilization: 42, ResetsAt: &r1, MeasuredAt: t0.Add(time.Hour)},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "week", Utilization: 41, ResetsAt: &r1, MeasuredAt: t0.Add(2 * time.Hour)},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "week", Utilization: 51, ResetsAt: &r1, MeasuredAt: t0.Add(3 * time.Hour)},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "week", Utilization: 5, ResetsAt: &r2, MeasuredAt: t0.Add(4 * time.Hour)},
		{ToolAccountID: 1, Provider: "google", Scope: "gemini", Window: "week", Utilization: 8, ResetsAt: &r2, MeasuredAt: t0.Add(5 * time.Hour)},
	}
	got := ComputePositiveQuotaDelta(samples)
	if math.Abs(got-30.0) > 0.01 {
		t.Fatalf("ComputePositiveQuotaDelta = %v, want 30", got)
	}
}

func TestComputeAccountQuotaDeltasIgnoresGoogleSecondaryPool(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	r1 := t0.Add(5 * 24 * time.Hour)
	samples := []QuotaHistorySample{
		{ToolAccountID: 10, Provider: "google", Scope: "gemini", Window: "week", Utilization: 30, ResetsAt: &r1, MeasuredAt: t0},
		{ToolAccountID: 10, Provider: "google", Scope: "gemini", Window: "week", Utilization: 51, ResetsAt: &r1, MeasuredAt: t0.Add(2 * time.Hour)},
		{ToolAccountID: 10, Provider: "google", Scope: "claude_gpt", Window: "week", Utilization: 10, ResetsAt: &r1, MeasuredAt: t0},
		{ToolAccountID: 10, Provider: "google", Scope: "claude_gpt", Window: "week", Utilization: 100, ResetsAt: &r1, MeasuredAt: t0.Add(2 * time.Hour)},
		{ToolAccountID: 20, Provider: "opencode", Scope: "", Window: "day", Utilization: 0, MeasuredAt: t0},
		{ToolAccountID: 20, Provider: "opencode", Scope: "", Window: "day", Utilization: 100, MeasuredAt: t0.Add(time.Hour)},
	}
	deltas := ComputeAccountQuotaDeltas(samples)
	if len(deltas) != 1 {
		t.Fatalf("expected 1 measurable delta, got %+v", deltas)
	}
	if d := deltas[10]; d.DeltaPct != 21.0 || d.Scope != "gemini" || d.UncertaintyPct != 20 {
		t.Fatalf("unexpected google delta: %+v", d)
	}
}

func TestAttributeSessionQuotaSharesWeightsByTierAndActiveTokens(t *testing.T) {
	t.Parallel()
	accID := int64(10)
	deltas := map[int64]AccountQuotaDelta{
		10: {AccountID: 10, Provider: "google", Scope: "gemini", Window: "week", DeltaPct: 20.0, UncertaintyPct: 20},
	}
	sessions := []SessionWeightInput{
		{SessionID: 1, ToolAccountID: &accID, Provider: "google", Level: "expert", Input: 1000, Output: 1000},
		{SessionID: 2, ToolAccountID: &accID, Provider: "google", Level: "standard", Input: 1000, Output: 1000},
		{SessionID: 3, Provider: "opencode", Level: "standard", Input: 5000, Output: 5000},
	}
	shares, byProv := AttributeSessionQuotaShares(deltas, sessions)
	if _, ok := shares[3]; ok {
		t.Fatalf("unmeasured opencode session should not receive quota share: %+v", shares)
	}
	if math.Abs(shares[1]-13.33) > 0.02 || math.Abs(shares[2]-6.67) > 0.02 {
		t.Fatalf("unexpected shares: %+v", shares)
	}
	if byProv["google"].WeightedTotal != 18000 {
		t.Fatalf("unexpected provider weighted total: %+v", byProv["google"])
	}
}

func TestResolveUsageSessionProviderDistinguishesOpenCodeAccounts(t *testing.T) {
	t.Parallel()
	if got := ResolveUsageSessionProvider("opencode", "opencode", "opencode"); got != "opencode" {
		t.Fatalf("bound opencode account resolved to %q", got)
	}
	if got := ResolveUsageSessionProvider("openrouter", "opencode", "opencode"); got != "openrouter" {
		t.Fatalf("bound openrouter account resolved to %q", got)
	}
	if got := ResolveUsageSessionProvider("kilo", "opencode", "opencode"); got != "kilo" {
		t.Fatalf("bound kilo account resolved to %q", got)
	}
	if got := ResolveUsageSessionProvider("requesty", "opencode", "opencode"); got != "requesty" {
		t.Fatalf("bound requesty account resolved to %q", got)
	}
	if got := ResolveUsageSessionProvider("local", "opencode", "opencode"); got != "local" {
		t.Fatalf("bound local account resolved to %q", got)
	}
	if got := ResolveUsageSessionProvider("google", "gemini", "gemini"); got != "google" {
		t.Fatalf("google resolved to %q", got)
	}
}

func TestResolveUsageSessionProviderFallsBackStrictlyToToolDefault(t *testing.T) {
	t.Parallel()
	for _, tool := range []string{"opencode", "pi", "dsh"} {
		if got := ResolveUsageSessionProvider("", tool, tool); got != ProviderOfTool(tool) {
			t.Fatalf("%s: unbound session resolved to %q, want tool default %q", tool, got, ProviderOfTool(tool))
		}
	}
	if got := ResolveUsageSessionProvider("", "", "gemini"); got != "google" {
		t.Fatalf("adapter fallback resolved to %q, want google", got)
	}
	if got := ResolveUsageSessionProvider("local", "pi", "pi"); got != "local" {
		t.Fatalf("bound local account resolved to %q, want local", got)
	}
}

func TestBuildPaidQuotaEstimatesAndEmpiricalMargin(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	r1 := t0.Add(7 * 24 * time.Hour)
	accA := int64(101)
	accB := int64(102)
	accC := int64(103)
	accD := int64(104)

	accounts := []PaidQuotaAccountInput{
		{AccountID: accA, Label: "Claude Pro A", Provider: "anthropic"},
		{AccountID: accB, Label: "Claude Pro B", Provider: "anthropic"},
		{AccountID: accC, Label: "Claude Sparse", Provider: "anthropic"},
		{AccountID: accD, Label: "Claude Fractional", Provider: "anthropic"},
	}

	// accB has the same provider as accA and must stay distinct from it.
	cw5m := int64(500_000)
	samples := []QuotaHistorySample{
		{ToolAccountID: accA, Provider: "anthropic", Window: "week", Utilization: 10, ResetsAt: &r1, MeasuredAt: t0},
		{ToolAccountID: accA, Provider: "anthropic", Window: "week", Utilization: 15, ResetsAt: &r1, MeasuredAt: t0.Add(time.Hour)},
		{ToolAccountID: accA, Provider: "anthropic", Window: "week", Utilization: 21, ResetsAt: &r1, MeasuredAt: t0.Add(2 * time.Hour)},
		{ToolAccountID: accA, Provider: "anthropic", Window: "week", Utilization: 25, ResetsAt: &r1, MeasuredAt: t0.Add(3 * time.Hour)},

		{ToolAccountID: accB, Provider: "anthropic", Window: "week", Utilization: 20, ResetsAt: &r1, MeasuredAt: t0},
		{ToolAccountID: accB, Provider: "anthropic", Window: "week", Utilization: 30, ResetsAt: &r1, MeasuredAt: t0.Add(time.Hour)},

		{ToolAccountID: accC, Provider: "anthropic", Window: "week", Utilization: 40, ResetsAt: &r1, MeasuredAt: t0},

		{ToolAccountID: accD, Provider: "anthropic", Window: "week", Utilization: 10.0, ResetsAt: &r1, MeasuredAt: t0},
		{ToolAccountID: accD, Provider: "anthropic", Window: "week", Utilization: 12.5, ResetsAt: &r1, MeasuredAt: t0.Add(time.Hour)},
		{ToolAccountID: accD, Provider: "anthropic", Window: "week", Utilization: 15.0, ResetsAt: &r1, MeasuredAt: t0.Add(2 * time.Hour)},
		{ToolAccountID: accD, Provider: "anthropic", Window: "week", Utilization: 17.5, ResetsAt: &r1, MeasuredAt: t0.Add(3 * time.Hour)},
	}

	sessions := []SessionWeightInput{
		{
			SessionID: 1, ToolAccountID: &accA, Tool: "claude-code", Provider: "anthropic", Model: "claude-opus-5-5",
			Minutes: []UsageCostMinute{
				{Minute: t0.Add(10 * time.Minute), Input: 1_000_000, CacheWrite: 500_000, CacheWriteReported: true, CacheWrite5m: &cw5m},
				{Minute: t0.Add(70 * time.Minute), Input: 1_000_000},
				{Minute: t0.Add(130 * time.Minute), Input: 1_000_000},
			},
		},
		{
			SessionID: 2, ToolAccountID: &accA, Tool: "claude-code", Provider: "anthropic", Model: "unknown-model-z", Level: "standard",
			Minutes: []UsageCostMinute{
				{Minute: t0.Add(190 * time.Minute), Input: 1_000_000, CacheWrite: 500_000, CacheWriteReported: true},
			},
		},
		{
			SessionID: 3, ToolAccountID: &accB, Tool: "claude-code", Provider: "anthropic", Model: "claude-opus-5-5",
			Minutes: []UsageCostMinute{{Minute: t0.Add(10 * time.Minute), Input: 1_000_000}},
		},
		{
			SessionID: 4, ToolAccountID: &accC, Tool: "claude-code", Provider: "anthropic", Model: "claude-opus-5-5",
			Minutes: []UsageCostMinute{{Minute: t0.Add(10 * time.Minute), Input: 1_000_000}},
		},
		{
			SessionID: 5, ToolAccountID: &accD, Tool: "claude-code", Provider: "anthropic", Model: "claude-opus-5-5",
			Minutes: []UsageCostMinute{
				{Minute: t0.Add(10 * time.Minute), Input: 1_000_000},
				{Minute: t0.Add(70 * time.Minute), Input: 1_000_000},
				{Minute: t0.Add(130 * time.Minute), Input: 1_000_000},
			},
		},
	}

	ests, shares, margins := BuildPaidQuotaEstimatesAndShares(accounts, samples, sessions)
	if len(ests) != 4 {
		t.Fatalf("expected 4 distinct paid account estimates, got %d (%+v)", len(ests), ests)
	}
	byAcc := make(map[int64]apiv3.UsagePaidQuotaEstimate, len(ests))
	for _, e := range ests {
		byAcc[e.ToolAccountID] = e
	}

	eA := byAcc[accA]
	if eA.Status != apiv3.QuotaEstimateMeasured || eA.MeasureCount != 3 || eA.GaugeReadings != 4 || eA.SessionMeasures != 2 {
		t.Fatalf("accA estimate metadata = %+v", eA)
	}
	if eA.GaugeDeltaPct == nil || *eA.GaugeDeltaPct != 15.0 || eA.EstimatedSharePct == nil || math.Abs(*eA.EstimatedSharePct-15.0) > 0.02 {
		t.Fatalf("accA delta/share = %v / %v, want 15.0 / ~15.0", eA.GaugeDeltaPct, eA.EstimatedSharePct)
	}
	if eA.GaugeStepPct == nil || *eA.GaugeStepPct != 1.0 || eA.ErrorMarginPct == nil || *eA.ErrorMarginPct <= 2.0 {
		t.Fatalf("accA step/margin = %v / %v, want step=1.0 and margin > 2.0 (step+dispersion)", eA.GaugeStepPct, eA.ErrorMarginPct)
	}
	if eA.UnpricedShare <= 0 || eA.UnsplitShare <= 0 {
		t.Fatalf("expected positive UnpricedShare and UnsplitShare, got %+v", eA)
	}
	if math.Abs((shares[1]+shares[2])-15.0) > 0.02 {
		t.Fatalf("session shares for accA (%v + %v) must sum to 15.0", shares[1], shares[2])
	}
	if _, ok := margins[1]; !ok {
		t.Fatalf("expected session 1 margin when measure_count >= 3")
	}

	eB := byAcc[accB]
	if eB.Status != apiv3.QuotaEstimateInsufficientGauge || eB.MeasureCount != 1 || eB.ErrorMarginPct != nil || eB.GaugeDeltaPct == nil || *eB.GaugeDeltaPct != 10.0 {
		t.Fatalf("accB (<3 measures) = %+v, want insufficient_gauge and nil margin", eB)
	}
	if shares[3] != 10.0 {
		t.Fatalf("session 3 share = %v, want 10.0", shares[3])
	}
	if _, ok := margins[3]; ok {
		t.Fatalf("session 3 margin must be absent when measure_count < 3")
	}

	eC := byAcc[accC]
	if eC.Status != apiv3.QuotaEstimateInsufficientGauge || eC.GaugeDeltaPct != nil || eC.EstimatedSharePct != nil || eC.ErrorMarginPct != nil || eC.GaugeStepPct != nil {
		t.Fatalf("accC (<2 readings) = %+v, want all nil and insufficient_gauge", eC)
	}
	if _, ok := shares[4]; ok {
		t.Fatalf("session 4 must have no quota share when gauge readings < 2")
	}

	eD := byAcc[accD]
	if eD.Status != apiv3.QuotaEstimateMeasured || eD.GaugeStepPct == nil || *eD.GaugeStepPct != 0.0 || eD.ErrorMarginPct == nil || *eD.ErrorMarginPct != 0.0 {
		t.Fatalf("accD (fractional constant ratio) = %+v, want step=0 and margin=0", eD)
	}
}
