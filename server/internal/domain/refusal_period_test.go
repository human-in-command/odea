package domain

import (
	"testing"
	"time"
)

func TestRefusalOfAnEarlierPeriodIsOver(t *testing.T) {
	start := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	now := start.Add(time.Hour)
	full, later := 100.0, now.Add(time.Hour)
	refusal := func(at time.Time) QuotaWindow {
		return QuotaWindow{Source: QuotaSourceOutOfCredit, Utilization: &full, ResetsAt: &later, MeasuredAt: at}
	}
	old, current := refusal(start.Add(-time.Minute)), refusal(start.Add(time.Minute))
	if !RefusalPredatesPeriod(old, start) || RefusalHoldsInPeriod(old, start, now) {
		t.Error("a refusal older than the period must be over")
	}
	if RefusalPredatesPeriod(current, start) || !RefusalHoldsInPeriod(current, start, now) {
		t.Error("a refusal of the running period must hold")
	}
	if RefusalHoldsInPeriod(current, start, later) {
		t.Error("an expired refusal does not hold")
	}
	measured := old
	measured.Source = "connector"
	if RefusalPredatesPeriod(measured, start) {
		t.Error("a measured window is no refusal")
	}
}

func TestPauseOfAnEarlierPeriodIsOver(t *testing.T) {
	start := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	before := start.Add(-time.Hour)
	st := AdvanceAccountBackoff(nil, "quota exceeded", before, nil)
	read := ReadAccountBackoff(WriteAccountBackoff(nil, "", &st), "")
	if read == nil || !read.At.Equal(before) || !PausePredatesPeriod(read, start) {
		t.Errorf("a quota pause received before the period must be over: %+v", read)
	}
	unavailable := AdvanceAccountBackoff(nil, "503 service unavailable", before, nil)
	if PausePredatesPeriod(&unavailable, start) {
		t.Error("an outage pause says nothing of the plan period")
	}
	undated := st
	undated.At = time.Time{}
	if PausePredatesPeriod(ReadAccountBackoff(WriteAccountBackoff(nil, "", &undated), ""), start) {
		t.Error("a pause of unknown date is left to run")
	}
	if PausePredatesPeriod(nil, start) {
		t.Error("no pause, nothing to lift")
	}
}

func TestPeriodStartTakesTheLatest(t *testing.T) {
	a := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	b := a.Add(24 * time.Hour)
	now := b.Add(time.Hour)
	if got := PeriodStart([]*time.Time{nil, &b, &a}, now); got == nil || !got.Equal(b) {
		t.Errorf("PeriodStart = %v", got)
	}
	ahead := now.Add(time.Minute)
	if got := PeriodStart([]*time.Time{&ahead, &a}, now); got == nil || !got.Equal(a) {
		t.Errorf("a start still to come must be ignored, got %v", got)
	}
	if PeriodStart([]*time.Time{&ahead}, now) != nil {
		t.Error("a period still to come is not the running one")
	}
	if PeriodStart([]*time.Time{nil}, now) != nil {
		t.Error("no start reported")
	}
}

func TestAReadingWithoutShareLeavesTheFillingUnknown(t *testing.T) {
	now := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	end := now.Add(24 * time.Hour)
	acc := ToolAccount{ID: 7, Type: "subscription", Provider: "p",
		Capabilities: []byte(`{"present":{"odea/account.quota.read":{}}}`)}
	if !FillingKnown(acc, nil, now) {
		t.Error("a declared reading not made yet takes nothing out")
	}
	period := QuotaWindow{ToolAccountID: 7, ResetsAt: &end}
	if FillingKnown(acc, []QuotaWindow{period}, now) {
		t.Error("a period without a share says nothing of the filling")
	}
	half := 50.0
	measured := QuotaWindow{ToolAccountID: 7, Utilization: &half, ResetsAt: &end}
	if !FillingKnown(acc, []QuotaWindow{period, measured}, now) {
		t.Error("a measured share makes the filling known")
	}
}

func TestRefusalLiftedByReading(t *testing.T) {
	refusalAt := time.Date(2026, 12, 27, 1, 48, 0, 0, time.UTC)
	readAt := refusalAt.Add(49 * time.Minute)
	full, zero, half := 100.0, 0.0, 50.0
	refusal := func(scope string, measuredAt time.Time) QuotaWindow {
		return QuotaWindow{Scope: scope, WindowName: "5h", Utilization: &full, MeasuredAt: measuredAt, Source: QuotaSourceOutOfCredit}
	}
	reading := []QuotaWindow{
		{Scope: "gemini", WindowName: "5h", Utilization: &zero},
		{Scope: "claude-gpt", WindowName: "5h", Utilization: &full},
	}

	if !RefusalLiftedByReading(refusal("gemini", refusalAt), reading, readAt) {
		t.Error("newer reading with gemini < 100% must lift gemini refusal even while claude-gpt is 100%")
	}
	if RefusalLiftedByReading(refusal("claude-gpt", refusalAt), reading, readAt) {
		t.Error("claude-gpt refusal must not be lifted while claude-gpt is 100%")
	}
	if RefusalLiftedByReading(refusal("gemini", refusalAt), []QuotaWindow{{Scope: "claude-gpt", WindowName: "5h", Utilization: &zero}}, readAt) {
		t.Error("reading without gemini windows must not lift gemini refusal")
	}
	if RefusalLiftedByReading(refusal("gemini", refusalAt), reading, refusalAt) {
		t.Error("reading not newer than refusal must not lift it")
	}
	if RefusalLiftedByReading(refusal("gemini", refusalAt), []QuotaWindow{
		{Scope: "gemini", WindowName: "5h", Utilization: &half},
		{Scope: "gemini", WindowName: "week", Utilization: &full},
	}, readAt) {
		t.Error("if any window in that scope is >= 100%, refusal must not lift")
	}
	if RefusalLiftedByReading(refusal("gemini", refusalAt), []QuotaWindow{{Scope: "gemini", WindowName: "5h"}}, readAt) {
		t.Error("reading without measured utilization must not lift refusal")
	}
	measured := refusal("gemini", refusalAt)
	measured.Source = "connector"
	if RefusalLiftedByReading(measured, reading, readAt) {
		t.Error("non-refusal window must not be lifted")
	}
}
