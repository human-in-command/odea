package domain

import (
	"testing"
	"time"
)

func TestBuildWakeupPresentation(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

	t.Run("one-shot wakeup has nil recurrence", func(t *testing.T) {
		first := time.Date(2026, 12, 29, 15, 30, 0, 0, time.UTC)
		pres := BuildWakeupPresentation(now, first, &first, nil, "", &first, nil, time.UTC)
		if pres.Recurrence != nil {
			t.Fatalf("Recurrence = %q, want nil", *pres.Recurrence)
		}
		if pres.NextLabel == nil || *pres.NextLabel != "15:30" {
			t.Fatalf("NextLabel = %v, want 15:30", pres.NextLabel)
		}
		if pres.Cadence != "once, at 15:30" {
			t.Fatalf("Cadence = %q, want %q", pres.Cadence, "once, at 15:30")
		}
	})

	t.Run("interval wakeup sets recurrence", func(t *testing.T) {
		first := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
		ends := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
		intervalSec := 1800
		pres := BuildWakeupPresentation(now, first, &ends, &intervalSec, "", &first, nil, time.UTC)
		if pres.Recurrence == nil || *pres.Recurrence != pres.Cadence {
			t.Fatalf("Recurrence = %v, want %q", pres.Recurrence, pres.Cadence)
		}
		if pres.MaxTimes != 5 {
			t.Fatalf("MaxTimes = %d, want 5", pres.MaxTimes)
		}
	})

	t.Run("weekday wakeup sets recurrence", func(t *testing.T) {
		first := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
		ends := time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)
		pres := BuildWakeupPresentation(now, first, &ends, nil, "tue,thu", &first, nil, time.UTC)
		if pres.Recurrence == nil || *pres.Recurrence == "" {
			t.Fatalf("expected non-empty Recurrence, got %v", pres.Recurrence)
		}
		if pres.MaxTimes != 3 {
			t.Fatalf("MaxTimes = %d, want 3", pres.MaxTimes)
		}
	})

	t.Run("endless plan wakeup uses while-open label and zero max", func(t *testing.T) {
		first := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
		intervalSec := 3600
		pres := BuildWakeupPresentation(now, first, nil, &intervalSec, "", &first, nil, time.UTC)
		if pres.EndLabel != WakeupEndlessEndLabel || pres.MaxTimes != 0 {
			t.Fatalf("got EndLabel=%q MaxTimes=%d", pres.EndLabel, pres.MaxTimes)
		}
		if pres.Recurrence == nil || *pres.Recurrence != "every 1h, from 14:00 (while the thread is open)" {
			t.Fatalf("Cadence = %q", pres.Cadence)
		}
		presDays := BuildWakeupPresentation(now, first, nil, nil, "1,4", &first, nil, time.UTC)
		if presDays.EndLabel != WakeupEndlessEndLabel || presDays.MaxTimes != 0 {
			t.Fatalf("days got EndLabel=%q MaxTimes=%d", presDays.EndLabel, presDays.MaxTimes)
		}
	})
}

func TestSummarizeWakeupBody(t *testing.T) {
	if got := SummarizeWakeupBody("  hello\n\tworld  ", 50); got != "hello world" {
		t.Fatalf("got %q, want %q", got, "hello world")
	}
	if got := SummarizeWakeupBody("abcdefghij", 6); got != "abcde…" {
		t.Fatalf("got %q, want %q", got, "abcde…")
	}
}
