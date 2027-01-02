package domain

import (
	"strings"
	"testing"
	"time"
)

func TestPlanPausedWakeupsResumeNeverRingsMissedAndReportsSingleOnce(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	interval := 600
	singleDue := now.Add(-25 * time.Minute)
	recFirst := now.Add(-35 * time.Minute)
	recEnded := now.Add(-5 * time.Minute)
	future := now.Add(15 * time.Minute)

	actions := PlanPausedWakeupsResume([]PausedWakeup{
		{ID: 1, FirstFireAt: singleDue, EndsAt: &singleDue, NextFireAt: singleDue},
		{ID: 2, FirstFireAt: recFirst, IntervalSeconds: &interval, EndsAt: ptrTime(now.Add(time.Hour)), NextFireAt: recFirst},
		{ID: 3, FirstFireAt: recFirst, IntervalSeconds: &interval, EndsAt: &recEnded, NextFireAt: recFirst},
		{ID: 4, FirstFireAt: future, EndsAt: &future, NextFireAt: future},
		{ID: 5, FirstFireAt: recFirst, IntervalSeconds: &interval, NextFireAt: recFirst},
	}, now, time.UTC)

	if len(actions) != 4 {
		t.Fatalf("len(actions) = %d, want 4 (future skipped)", len(actions))
	}
	if actions[0].ID != 1 || actions[0].Kind != WakeupResumeReportMissed || actions[0].NextFireAt != nil ||
		actions[0].MissedDueAt == nil || !actions[0].MissedDueAt.Equal(singleDue) ||
		actions[0].EndReason != WakeupEndReasonMissedDuringPause {
		t.Fatalf("single missed = %+v, want report_missed at %v", actions[0], singleDue)
	}
	wantNext := recFirst.Add(40 * time.Minute)
	if actions[1].ID != 2 || actions[1].Kind != WakeupResumeReschedule || actions[1].NextFireAt == nil || !actions[1].NextFireAt.Equal(wantNext) {
		t.Fatalf("recurring missed = %+v, want reschedule to %v", actions[1], wantNext)
	}
	if actions[2].ID != 3 || actions[2].Kind != WakeupResumeStop || actions[2].EndReason != WakeupEndReasonEndedDuringPause {
		t.Fatalf("ended recurring = %+v, want stop ended_during_pause", actions[2])
	}
	if actions[3].ID != 5 || actions[3].Kind != WakeupResumeReschedule || actions[3].NextFireAt == nil || !actions[3].NextFireAt.Equal(wantNext) {
		t.Fatalf("endless recurring = %+v, want reschedule to %v", actions[3], wantNext)
	}
}

func TestWakeupMissedDuringPauseContent(t *testing.T) {
	due := time.Date(2027, 1, 2, 11, 35, 0, 0, time.UTC)
	line := WakeupMissedDuringPauseContent(7, due, "Check deploy")
	if !strings.HasPrefix(line, "Wake-up #7") || !strings.Contains(line, "2027-01-02T11:35:00Z") || !strings.Contains(line, "Check deploy") {
		t.Fatalf("missed content = %q", line)
	}
}
