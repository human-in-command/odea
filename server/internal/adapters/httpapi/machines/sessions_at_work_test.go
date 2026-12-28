package machines

import (
	"context"
	"testing"
	"time"

	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/ports"
	machinesports "odea/server/internal/ports/machines"
)

type atWorkClock struct{ now time.Time }

func (c atWorkClock) Now() time.Time { return c.now }

type atWorkPresences struct {
	ports.PresenceStore
	presences map[int64]ports.SessionPresence
}

func (p atWorkPresences) GetPresences(context.Context, []int64) (map[int64]ports.SessionPresence, error) {
	return p.presences, nil
}

func TestSessionsAtWorkFollowsTheSessionWorkState(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 15, 16, 0, 0, 0, time.UTC)
	inTurn := true

	cases := map[string]struct {
		presence ports.SessionPresence
		want     int
	}{
		"working":           {ports.SessionPresence{ActivityState: "working"}, 1},
		"waiting mid turn":  {ports.SessionPresence{ActivityState: "waiting", InTurn: &inTurn}, 0},
		"busy pulse":        {ports.SessionPresence{PulseState: "alive_busy", LastPulseAt: &now}, 1},
		"declared busy":     {ports.SessionPresence{Presence: "busy"}, 1},
		"declared, at rest": {ports.SessionPresence{Presence: "busy", ActivityState: "idle"}, 0},
		"background task":   {ports.SessionPresence{ActivityState: "working", ActivityBackground: true}, 0},
		"idle":              {ports.SessionPresence{ActivityState: "idle"}, 0},
		"turn flag, no act": {ports.SessionPresence{InTurn: &inTurn}, 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tc.presence.LastSeenAt = now
			handler := &Handler{deps: Deps{
				Clock:     atWorkClock{now},
				Ephemeral: atWorkPresences{presences: map[int64]ports.SessionPresence{1: tc.presence}},
			}}
			got := handler.sessionsAtWork(context.Background(), machinesapp.MachineOverviewDetail{
				OpenSessions: []machinesports.OverviewMachineSessionRow{{SessionID: 1}},
			})
			if got == nil || *got != tc.want {
				t.Fatalf("sessionsAtWork = %v, want %d", got, tc.want)
			}
		})
	}
}
