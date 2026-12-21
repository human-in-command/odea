package httpx

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// TestSessionAnswerWiring: the adapter hands the domain the state the runtime gives,
// plus the subscription and the measured progress, and shows what comes back (#895).
func TestSessionAnswerWiring(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	deliverer := "connector"
	heartbeat := now
	lastSeen := now
	busy := true
	presence := func() *ports.SessionPresence {
		return &ports.SessionPresence{InTurn: &busy, ActivityState: "working", LastSeenAt: now}
	}
	cases := []struct {
		name string
		in   SessionLiveStateInput
		want domain.SessionState
	}{
		{"a hibernated session on a suspended subscription will not wake",
			SessionLiveStateInput{Hibernated: true, Suspended: true}, domain.SessionStateWillNotAnswer},
		{"a hibernated session on a sound subscription stays hibernated",
			SessionLiveStateInput{Hibernated: true}, "hibernated"},
		{"a sleeping session whose process ended is still hibernated",
			SessionLiveStateInput{Hibernated: true, EndedAt: &heartbeat}, "hibernated"},
		{"a live session on a suspended subscription",
			SessionLiveStateInput{Deliverer: &deliverer, HeartbeatAt: &heartbeat, LastSeenAt: &lastSeen, Presence: presence(), Suspended: true},
			domain.SessionStateWillNotAnswer},
		// A long turn is a turn: nothing measures whether a tool was working, so
		// the server does not pretend to know (#895, #902 covers a mute turn).
		{"a long turn keeps its state",
			SessionLiveStateInput{Deliverer: &deliverer, HeartbeatAt: &heartbeat, LastSeenAt: &lastSeen, Presence: presence()},
			"busy"},
		{"an ended session keeps saying it ended",
			SessionLiveStateInput{EndedAt: &heartbeat, Suspended: true}, "ended"},
		{"a hibernated session whose host is out of reach stays out of reach",
			SessionLiveStateInput{Hibernated: true, HasDisconnection: true, Suspended: true}, "unreachable"},
	}
	for _, c := range cases {
		if got := deriveSessionLiveStateFull(now, c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
