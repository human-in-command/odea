package ui

import (
	"testing"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// The tests of this file prove that the typed silent sessions
// write the same JSON as the maps they replaced. Each former value is the map
// literal the handler built, copied as it was.

func TestSilentSessionsResponseWire(t *testing.T) {
	t.Parallel()
	last := "2026-12-05T15:00:00Z"
	presence := "busy"
	session := silentSessionJSON{Address: "a@m#c", Code: "c", Handle: "a@m", WorkState: domain.SessionWorkStateWorking, LastMessageAt: &last, Presence: &presence, Role: "", SessionID: 3, SilentMin: 40}
	session.SetSpaces(domain.SpaceSet{Keys: []string{"personal"}})
	bare := silentSessionJSON{Address: "a@m#d", Code: "d", Handle: "a@m", WorkState: domain.SessionWorkStateUnknown, SessionID: 4, SilentMin: 31}
	bare.SetSpaces(domain.SpaceSet{})
	thread := silentThreadJSON{Sessions: []silentSessionJSON{session, bare}, Subject: "s", ThreadID: 5}
	thread.SetSpaces(domain.SpaceSet{AllSpaces: true})
	former := map[string]any{
		"threshold_min": 30, "sessions": 2,
		"threads": []map[string]any{{
			"thread_id": int64(5), "subject": "s", "spaces": []string{}, "all_spaces": true,
			"sessions": []map[string]any{
				{"session_id": int64(3), "code": "c", "handle": "a@m", "address": "a@m#c", "role": "", "silent_min": 40,
					"last_message_at": any(last), "presence": any(presence), "work_state": "working", "spaces": []string{"personal"}, "all_spaces": false},
				{"session_id": int64(4), "code": "d", "handle": "a@m", "address": "a@m#d", "role": "", "silent_min": 31,
					"last_message_at": nil, "presence": nil, "work_state": "unknown", "spaces": []string{}, "all_spaces": false},
			},
		}},
	}
	assertSameJSONValue(t, "silent", former, silentSessionsResponse{Sessions: 2, Threads: []silentThreadJSON{thread}, ThresholdMin: 30})
}

// The work_state of a silent session is the domain's decision on its presence,
// never a second rule in the handler (#2891): each case is a presence the
// domain must read, and the bugs it guards against would show as a wrong state.
func TestSilentSessionItemWorkStateFollowsDomain(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	fresh := now.Add(-10 * time.Second)
	stale := now.Add(-10 * time.Minute)
	cand := uiapp.UISilentCandidate{SessionID: 7, Handle: "a@m", Code: "c"}
	cases := []struct {
		name string
		pres *ports.SessionPresence
		want domain.SessionWorkState
	}{
		{
			name: "background task alone with a fresh measure and a live pulse",
			pres: &ports.SessionPresence{SessionID: 7, ActivityState: "working", ActivityBackground: true,
				ActivityAt: &fresh, PulseState: "alive_busy", LastPulseAt: &fresh, LastSeenAt: fresh},
			want: domain.SessionWorkStateBackground,
		},
		{
			name: "busy pulse whose last beat is stale is not working",
			pres: &ports.SessionPresence{SessionID: 7, PulseState: "alive_busy", LastPulseAt: &stale},
			want: domain.SessionWorkStateUnknown,
		},
		{
			name: "turn in progress with a fresh measure",
			pres: &ports.SessionPresence{SessionID: 7, InTurn: boolPtr(true), LastSeenAt: fresh},
			want: domain.SessionWorkStateWorking,
		},
		{
			name: "no presence at all",
			pres: nil,
			want: domain.SessionWorkStateUnknown,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			presMap := map[int64]ports.SessionPresence{}
			if tc.pres != nil {
				presMap[7] = *tc.pres
			}
			got := silentSessionItem(cand, presMap, map[int64]domain.SpaceSet{}, now)
			if got.WorkState != tc.want {
				t.Fatalf("work_state = %q, want %q", got.WorkState, tc.want)
			}
		})
	}
}
