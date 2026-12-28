package domain

import (
	"testing"
	"time"
)

func TestDecideSessionWorkState(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 15, 16, 0, 0, 0, time.UTC)
	stale := now.Add(-15 * time.Minute)
	inTurn := true

	cases := map[string]struct {
		in   PresenceFacts
		want SessionWorkState
	}{
		"working":                        {PresenceFacts{ActivityState: "working", LastSeenAt: now}, SessionWorkStateWorking},
		"waiting mid turn":               {PresenceFacts{ActivityState: "waiting", InTurn: &inTurn, LastSeenAt: now}, SessionWorkStateWaiting},
		"background task at rest":        {PresenceFacts{ActivityState: "idle", Background: true, LastSeenAt: now}, SessionWorkStateBackground},
		"background task, process held":  {PresenceFacts{ActivityState: "working", Background: true, LastSeenAt: now}, SessionWorkStateBackground},
		"stale background task":          {PresenceFacts{ActivityState: "idle", Background: true, ActivityAt: &stale, LastSeenAt: now}, SessionWorkStateUnknown},
		"turn flag without measure":      {PresenceFacts{InTurn: &inTurn, LastSeenAt: now}, SessionWorkStateWorking},
		"busy pulse without measure":     {PresenceFacts{PulseState: "alive_busy", LastPulseAt: &now, LastSeenAt: now}, SessionWorkStateWorking},
		"old busy pulse":                 {PresenceFacts{PulseState: "alive_busy", LastPulseAt: &stale, LastSeenAt: now}, SessionWorkStateUnknown},
		"declared busy, no measure":      {PresenceFacts{Presence: "busy", LastSeenAt: now}, SessionWorkStateWorking},
		"declared busy, measured idle":   {PresenceFacts{Presence: "busy", ActivityState: "idle", LastSeenAt: now}, SessionWorkStateIdle},
		"declared busy, stale measure":   {PresenceFacts{Presence: "busy", ActivityState: "idle", ActivityAt: &stale, LastSeenAt: now}, SessionWorkStateWorking},
		"idle":                           {PresenceFacts{ActivityState: "idle", LastSeenAt: now}, SessionWorkStateIdle},
		"nothing measured":               {PresenceFacts{LastSeenAt: now}, SessionWorkStateUnknown},
		"background task is not in turn": {PresenceFacts{InTurn: &inTurn, Background: true, LastSeenAt: now}, SessionWorkStateBackground},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := DecideSessionWorkState(tc.in, now)
			if got != tc.want || !got.Valid() {
				t.Fatalf("DecideSessionWorkState = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLegacyBackgroundActivity(t *testing.T) {
	t.Parallel()
	cases := []struct {
		state, detail string
		want          bool
	}{
		{"idle", "job de fond", true},
		{"idle", "background job", true},
		{"working", "background", true},
		{"working", "tour", false},
		{"idle", "error", false},
		{"waiting", "background", false},
	}
	for _, tc := range cases {
		if got := LegacyBackgroundActivity(tc.state, tc.detail); got != tc.want {
			t.Errorf("LegacyBackgroundActivity(%q, %q) = %v, want %v", tc.state, tc.detail, got, tc.want)
		}
	}
}
