package domain

import (
	"testing"
	"time"
)

func TestAutoHandoffPaceWaits(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time {
		at := now.Add(-d)
		return &at
	}
	cases := []struct {
		name string
		last *time.Time
		want bool
	}{
		{"owner with no automatic handoff", nil, false},
		{"last handoff just now", ago(0), true},
		{"last handoff 30 seconds ago", ago(30 * time.Second), true},
		{"last handoff exactly one interval ago", ago(AutoHandoffPaceInterval), false},
		{"last handoff two minutes ago", ago(2 * time.Minute), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AutoHandoffPaceWaits(tc.last, now); got != tc.want {
				t.Fatalf("AutoHandoffPaceWaits = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAutoHandoffPaceIntervalFollowsTheNumberPerMinute(t *testing.T) {
	if AutoHandoffPaceInterval*AutoHandoffsPerOwnerPerMinute != time.Minute {
		t.Fatalf("interval %v times %d per minute must be one minute", AutoHandoffPaceInterval, AutoHandoffsPerOwnerPerMinute)
	}
}
