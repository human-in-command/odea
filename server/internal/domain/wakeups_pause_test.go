package domain

import (
	"testing"
	"time"
)

func TestWakeupsPausedIsOffByDefault(t *testing.T) {
	if DefaultWakeupsPaused {
		t.Fatalf("DefaultWakeupsPaused must be false by default")
	}
}

func TestPlanWakeupsResumeRecurringIntervalAdvancesStrictlyFuture(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 12, 0, 0, time.UTC)
	interval := 300
	first := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	ends := time.Date(2026, 12, 13, 11, 0, 0, 0, time.UTC)

	actions := PlanWakeupsResume([]PausedWakeup{
		{
			ID:              1,
			FirstFireAt:     first,
			IntervalSeconds: &interval,
			EndsAt:          &ends,
			NextFireAt:      first,
		},
	}, now, time.UTC)

	if len(actions) != 1 {
		t.Fatalf("len(actions) = %d, want 1", len(actions))
	}
	got := actions[0]
	wantNext := time.Date(2026, 12, 13, 10, 15, 0, 0, time.UTC)
	if got.ID != 1 || got.Kind != WakeupResumeReschedule || got.NextFireAt == nil || !got.NextFireAt.Equal(wantNext) {
		t.Fatalf("got %+v, want reschedule to %v", got, wantNext)
	}
}

func TestPlanWakeupsResumeRecurringIntervalExactBoundaryMovesNext(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 15, 0, 0, time.UTC)
	interval := 300
	first := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	ends := time.Date(2026, 12, 13, 11, 0, 0, 0, time.UTC)

	actions := PlanWakeupsResume([]PausedWakeup{
		{
			ID:              2,
			FirstFireAt:     first,
			IntervalSeconds: &interval,
			EndsAt:          &ends,
			NextFireAt:      now,
		},
	}, now, time.UTC)

	if len(actions) != 1 {
		t.Fatalf("len(actions) = %d, want 1", len(actions))
	}
	wantNext := time.Date(2026, 12, 13, 10, 20, 0, 0, time.UTC)
	if actions[0].Kind != WakeupResumeReschedule || actions[0].NextFireAt == nil || !actions[0].NextFireAt.Equal(wantNext) {
		t.Fatalf("got %+v, want reschedule strictly after now to %v", actions[0], wantNext)
	}
}

func TestPlanWakeupsResumeRecurringPastEndsAtStops(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 12, 0, 0, time.UTC)
	interval := 300
	first := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	ends := time.Date(2026, 12, 13, 10, 10, 0, 0, time.UTC)

	actions := PlanWakeupsResume([]PausedWakeup{
		{
			ID:              3,
			FirstFireAt:     first,
			IntervalSeconds: &interval,
			EndsAt:          &ends,
			NextFireAt:      first,
		},
	}, now, time.UTC)

	if len(actions) != 1 {
		t.Fatalf("len(actions) = %d, want 1", len(actions))
	}
	got := actions[0]
	if got.ID != 3 || got.Kind != WakeupResumeStop || got.NextFireAt != nil || got.EndReason != WakeupEndReasonEndedDuringPause {
		t.Fatalf("got %+v, want stop with reason %q", got, WakeupEndReasonEndedDuringPause)
	}
}

func TestPlanWakeupsResumeWeekdaySchedule(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatalf("load Europe/Paris: %v", err)
	}
	first := time.Date(2026, 12, 14, 9, 0, 0, 0, paris).UTC()
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, paris).UTC()
	endsFuture := time.Date(2026, 12, 31, 23, 0, 0, 0, paris).UTC()
	endsPassed := time.Date(2026, 12, 17, 23, 0, 0, 0, paris).UTC()

	actions := PlanWakeupsResume([]PausedWakeup{
		{ID: 10, FirstFireAt: first, Days: "1,3,5", EndsAt: &endsFuture, NextFireAt: first},
		{ID: 11, FirstFireAt: first, Days: "1,3,5", EndsAt: &endsPassed, NextFireAt: first},
	}, now, paris)

	if len(actions) != 2 {
		t.Fatalf("len(actions) = %d, want 2", len(actions))
	}
	wantFri := time.Date(2026, 12, 18, 9, 0, 0, 0, paris).UTC()
	if actions[0].Kind != WakeupResumeReschedule || actions[0].NextFireAt == nil || !actions[0].NextFireAt.Equal(wantFri) {
		t.Fatalf("action[0] = %+v, want reschedule to %v", actions[0], wantFri)
	}
	if actions[1].Kind != WakeupResumeStop || actions[1].NextFireAt != nil || actions[1].EndReason != WakeupEndReasonEndedDuringPause {
		t.Fatalf("action[1] = %+v, want stop", actions[1])
	}
}

func TestPlanWakeupsResumeStaggersOneShotsAndSkipsFuture(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	interval := 600
	past1 := now.Add(-30 * time.Minute)
	past2 := now.Add(-20 * time.Minute)
	past3 := now.Add(-5 * time.Minute)
	future := now.Add(15 * time.Minute)
	ends1h := now.Add(time.Hour)

	actions := PlanWakeupsResume([]PausedWakeup{
		{ID: 101, FirstFireAt: past1, EndsAt: &past1, NextFireAt: past1},
		{ID: 102, FirstFireAt: past2, IntervalSeconds: &interval, EndsAt: &ends1h, NextFireAt: past2},
		{ID: 103, FirstFireAt: past2, EndsAt: &past2, NextFireAt: past2},
		{ID: 104, FirstFireAt: future, EndsAt: &future, NextFireAt: future},
		{ID: 105, FirstFireAt: past3, EndsAt: &past3, NextFireAt: past3},
	}, now, time.UTC)

	if len(actions) != 4 {
		t.Fatalf("len(actions) = %d, want 4 (future wakeup skipped)", len(actions))
	}
	if actions[0].ID != 101 || actions[0].Kind != WakeupResumeReschedule || !actions[0].NextFireAt.Equal(now) {
		t.Fatalf("one-shot #0 = %+v, want now (%v)", actions[0], now)
	}
	if actions[1].ID != 102 || actions[1].Kind != WakeupResumeReschedule || !actions[1].NextFireAt.Equal(now.Add(10*time.Minute)) {
		t.Fatalf("recurring = %+v, want %v", actions[1], now.Add(10*time.Minute))
	}
	if actions[2].ID != 103 || actions[2].Kind != WakeupResumeReschedule || !actions[2].NextFireAt.Equal(now.Add(10*time.Second)) {
		t.Fatalf("one-shot #1 = %+v, want now+10s", actions[2])
	}
	if actions[3].ID != 105 || actions[3].Kind != WakeupResumeReschedule || !actions[3].NextFireAt.Equal(now.Add(20*time.Second)) {
		t.Fatalf("one-shot #2 = %+v, want now+20s", actions[3])
	}
}

func TestComputeNextWakeupFireEndlessResumesAfterLongOutage(t *testing.T) {
	first := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	interval := 3600
	afterMonths := time.Date(2026, 7, 15, 14, 25, 0, 0, time.UTC)

	nextInterval := ComputeNextWakeupFire(first, &interval, "", nil, afterMonths, time.UTC)
	wantInterval := time.Date(2026, 7, 15, 15, 0, 0, 0, time.UTC)
	if nextInterval == nil || !nextInterval.Equal(wantInterval) {
		t.Fatalf("endless interval after outage = %v, want %v", nextInterval, wantInterval)
	}

	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatalf("load Europe/Paris: %v", err)
	}
	firstWeekday := time.Date(2026, 1, 5, 9, 0, 0, 0, paris).UTC()
	afterOutage := time.Date(2026, 8, 12, 10, 0, 0, 0, paris).UTC() // Wednesday
	nextDays := ComputeNextWakeupFire(firstWeekday, nil, "1,4", nil, afterOutage, paris)
	wantThu := time.Date(2026, 8, 13, 9, 0, 0, 0, paris).UTC()
	if nextDays == nil || !nextDays.Equal(wantThu) {
		t.Fatalf("endless weekday after outage = %v, want %v", nextDays, wantThu)
	}
}
