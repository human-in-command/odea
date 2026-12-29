package domain

import (
	"testing"
	"time"
)

func TestBuildWakeupPresentation(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

	t.Run("one-shot wakeup has nil recurrence", func(t *testing.T) {
		first := time.Date(2026, 12, 29, 15, 30, 0, 0, time.UTC)
		pres := BuildWakeupPresentation(now, first, first, nil, "", &first, nil, time.UTC)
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
		pres := BuildWakeupPresentation(now, first, ends, &intervalSec, "", &first, nil, time.UTC)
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
		pres := BuildWakeupPresentation(now, first, ends, nil, "tue,thu", &first, nil, time.UTC)
		if pres.Recurrence == nil || *pres.Recurrence == "" {
			t.Fatalf("expected non-empty Recurrence, got %v", pres.Recurrence)
		}
		if pres.MaxTimes != 3 {
			t.Fatalf("MaxTimes = %d, want 3", pres.MaxTimes)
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
