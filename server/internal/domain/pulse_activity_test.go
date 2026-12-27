package domain

import (
	"testing"
	"time"
)

func TestComputePulseSessionActivity(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)

	t.Run("long running session uses full window", func(t *testing.T) {
		t.Parallel()
		got := ComputePulseSessionActivity(now, time.Hour, PulseSessionActivityInput{
			SessionID:              10,
			StartedAt:              now.Add(-3 * time.Hour),
			OpenThreads:            3,
			ActiveOpenThreads:      2,
			Interlocutors:          4,
			MessagesSent:           12,
			MessagesReceived:       18,
			WindowMessagesSent:     4,
			WindowMessagesReceived: 5,
		})
		if got.OpenThreads != 3 || got.ActiveOpenThreads != 2 || got.Interlocutors != 4 {
			t.Fatalf("unexpected topology counts: %+v", got)
		}
		if got.MessagesSent != 12 || got.MessagesReceived != 18 {
			t.Fatalf("unexpected lifetime counts: %+v", got)
		}
		if got.WindowS != 3600 || got.WindowMessagesSent != 4 || got.WindowMessagesReceived != 5 {
			t.Fatalf("unexpected window counts: %+v", got)
		}
		if got.MessagesPerHour != 9.0 {
			t.Fatalf("MessagesPerHour = %v, want 9.0", got.MessagesPerHour)
		}
	})

	t.Run("recent session scales rate by elapsed time", func(t *testing.T) {
		t.Parallel()
		got := ComputePulseSessionActivity(now, time.Hour, PulseSessionActivityInput{
			SessionID:              11,
			StartedAt:              now.Add(-15 * time.Minute),
			WindowMessagesSent:     2,
			WindowMessagesReceived: 3,
		})
		if got.MessagesPerHour != 20.0 {
			t.Fatalf("MessagesPerHour = %v, want 20.0", got.MessagesPerHour)
		}
	})

	t.Run("brand new session clamps denominator to one minute", func(t *testing.T) {
		t.Parallel()
		got := ComputePulseSessionActivity(now, time.Hour, PulseSessionActivityInput{
			SessionID:          12,
			StartedAt:          now.Add(-10 * time.Second),
			WindowMessagesSent: 1,
		})
		if got.MessagesPerHour != 60.0 {
			t.Fatalf("MessagesPerHour = %v, want 60.0", got.MessagesPerHour)
		}
	})

	t.Run("zero window defaults to one hour and negative counts clamp", func(t *testing.T) {
		t.Parallel()
		got := ComputePulseSessionActivity(now, 0, PulseSessionActivityInput{
			SessionID:              13,
			OpenThreads:            -1,
			ActiveOpenThreads:      -2,
			Interlocutors:          -3,
			MessagesSent:           -4,
			MessagesReceived:       -5,
			WindowMessagesSent:     -6,
			WindowMessagesReceived: -7,
		})
		if got.WindowS != 3600 {
			t.Fatalf("WindowS = %d, want 3600", got.WindowS)
		}
		if got.OpenThreads != 0 || got.ActiveOpenThreads != 0 || got.Interlocutors != 0 ||
			got.MessagesSent != 0 || got.MessagesReceived != 0 ||
			got.WindowMessagesSent != 0 || got.WindowMessagesReceived != 0 ||
			got.MessagesPerHour != 0 {
			t.Fatalf("expected all clamped to 0, got %+v", got)
		}
	})
}
