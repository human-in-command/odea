package httpapi

import (
	"testing"

	"odea/server/internal/domain"
)

// The tests of this file prove that the typed silent sessions
// write the same JSON as the maps they replaced. Each former value is the map
// literal the handler built, copied as it was.

func TestSilentSessionsResponseWire(t *testing.T) {
	t.Parallel()
	last := "2026-12-05T15:00:00Z"
	presence := "busy"
	session := silentSessionJSON{Address: "a@m#c", Code: "c", Handle: "a@m", InTurn: true, LastMessageAt: &last, Presence: &presence, Role: "", SessionID: 3, SilentMin: 40}
	session.SetSpaces(domain.SpaceSet{Keys: []string{"personal"}})
	bare := silentSessionJSON{Address: "a@m#d", Code: "d", Handle: "a@m", SessionID: 4, SilentMin: 31}
	bare.SetSpaces(domain.SpaceSet{})
	thread := silentThreadJSON{Sessions: []silentSessionJSON{session, bare}, Subject: "s", ThreadID: 5}
	thread.SetSpaces(domain.SpaceSet{AllSpaces: true})
	former := map[string]any{
		"threshold_min": 30, "sessions": 2,
		"threads": []map[string]any{{
			"thread_id": int64(5), "subject": "s", "spaces": []string{}, "all_spaces": true,
			"sessions": []map[string]any{
				{"session_id": int64(3), "code": "c", "handle": "a@m", "address": "a@m#c", "role": "", "silent_min": 40,
					"last_message_at": any(last), "presence": any(presence), "in_turn": true, "spaces": []string{"personal"}, "all_spaces": false},
				{"session_id": int64(4), "code": "d", "handle": "a@m", "address": "a@m#d", "role": "", "silent_min": 31,
					"last_message_at": nil, "presence": nil, "in_turn": false, "spaces": []string{}, "all_spaces": false},
			},
		}},
	}
	assertSameJSONValue(t, "silent", former, silentSessionsResponse{Sessions: 2, Threads: []silentThreadJSON{thread}, ThresholdMin: 30})
}
