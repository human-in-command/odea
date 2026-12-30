package domain

import (
	"strings"
	"testing"
	"time"
)

func TestStepsReminderNamesItsCause(t *testing.T) {
	t.Parallel()
	if rem := StepsReminder(7, false, false); rem != nil {
		t.Fatalf("fresh steps reminded: %+v", rem)
	}
	for name, c := range map[string]struct {
		stale, ended bool
		want         string
	}{
		"stale": {stale: true, want: "not updated for 24 h"},
		"ended": {ended: true, want: "a session delegated from it has ended"},
		"both":  {stale: true, ended: true, want: "a session delegated from it has ended"},
	} {
		rem := StepsReminder(7, c.stale, c.ended)
		if rem == nil || rem.Rule != ConductRuleStepsStale || !strings.Contains(rem.Line, c.want) ||
			!strings.Contains(rem.Line, "`odea steps 7`") {
			t.Errorf("%s: %+v", name, rem)
		}
	}
}

func TestSuccessorStepsLinesKeepOneLinePerThread(t *testing.T) {
	t.Parallel()
	updatedAt := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	threads := []HandoffThreadInventory{
		{ID: 7, Steps: []ThreadStep{
			{ID: 1, Body: "write\nthe steps", Status: ThreadStepStatusDone, UpdatedAt: updatedAt},
			{ID: 2, Body: strings.Repeat("a", 200), Status: ThreadStepStatusInProgress, UpdatedAt: updatedAt},
			{ID: 3, Body: "review", Status: ThreadStepStatusToDiscuss, UpdatedAt: updatedAt},
		}},
		{ID: 8},
		{ID: 9, StepsUnread: true},
	}
	lines := successorStepsLines(threads)
	if len(lines) != 3 || lines[0] != "" || lines[2] != "Steps of #9 could not be read." {
		t.Fatalf("lines = %q", lines)
	}
	want := "Steps of #7: [done] write the steps; [in progress] "
	if !strings.HasPrefix(lines[1], want) || !strings.HasSuffix(lines[1], "; [to discuss] review.") ||
		strings.ContainsAny(lines[1], "\n") || len(lines[1]) > 200 {
		t.Errorf("line = %q", lines[1])
	}
	if got := successorStepsLines(threads[1:2]); got != nil {
		t.Errorf("a thread without steps adds %q", got)
	}
}
