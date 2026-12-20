package httpapi

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
)

// TestSessionsWireBytes freezes the exact JSON bytes emitted by
// connectorSessionsResponseJSON and sessionJSON before moving Session,
// OptionalNull, WakeMode, RelaunchState, and PresenceState to shared/apiv3.
func TestSessionsWireBytes(t *testing.T) {
	t.Parallel()

	key := "sess-key-1"
	pid := 4242
	deliv := "connector"
	meas := "2026-12-20T10:00:00Z"
	presNote := "focus <deep> & quiet"
	presAt := "2026-12-20T10:05:00Z"

	cases := []struct {
		name string
		in   any
		want string
	}{
		{
			name: "connector_sessions_empty",
			in: connectorSessionsResponseJSON{
				Machine:  "sentinel",
				Sessions: []sessionJSON{},
			},
			want: `{"machine":"sentinel","sessions":[]}`,
		},
		{
			name: "session_minimal_absent_optionals",
			in: sessionJSON{
				ID:            11,
				SessionID:     11,
				Code:          "ab12c",
				Handle:        "agent@sentinel#ab12c",
				Name:          "agent",
				AgentType:     "claude-code",
				Adapter:       "claude-code",
				Machine:       "sentinel",
				Repo:          "/repo",
				Role:          "dev",
				WakeMode:      domain.WakeModePush,
				RelaunchState: domain.RelaunchStateNone,
				StartedAt:     "2026-12-20T09:00:00Z",
				LastSeenAt:    "2026-12-20T10:00:00Z",
			},
			want: `{"id":11,"session_id":11,"code":"ab12c","handle":"agent@sentinel#ab12c","name":"agent","agent_type":"claude-code","adapter":"claude-code","session_key":null,"pid":null,"machine":"sentinel","repo":"/repo","role":"dev","wake_mode":"push","relaunch_state":"none","started_at":"2026-12-20T09:00:00Z","last_seen_at":"2026-12-20T10:00:00Z"}`,
		},
		{
			name: "session_full_with_optionals_and_unknown_enums",
			in: connectorSessionsResponseJSON{
				Machine: "sentinel",
				Sessions: []sessionJSON{
					{
						ID:            12,
						SessionID:     12,
						Code:          "cd34e",
						Handle:        "dev@sentinel#cd34e",
						Name:          "dev",
						AgentType:     "gemini",
						Adapter:       "gemini",
						SessionKey:    &key,
						PID:           &pid,
						Machine:       "sentinel",
						Repo:          "/repo",
						Role:          "worker",
						WakeMode:      domain.WakeMode("future_wake"),
						RelaunchState: domain.RelaunchState("future_relaunch"),
						StartedAt:     "2026-12-20T09:00:00Z",
						LastSeenAt:    "2026-12-20T10:00:00Z",
						TaskContract:  json.RawMessage(`{"type":"object"}`),
						Deliverer:     optPtr(&deliv),
						MeasuredAt:    optPtr(&meas),
						Presence:      optValue(domain.PresenceState("future_presence")),
						PresenceNote:  optPtr(&presNote),
						PresenceAt:    optPtr(&presAt),
					},
				},
			},
			want: `{"machine":"sentinel","sessions":[{"id":12,"session_id":12,"code":"cd34e","handle":"dev@sentinel#cd34e","name":"dev","agent_type":"gemini","adapter":"gemini","session_key":"sess-key-1","pid":4242,"machine":"sentinel","repo":"/repo","role":"worker","wake_mode":"future_wake","relaunch_state":"future_relaunch","started_at":"2026-12-20T09:00:00Z","last_seen_at":"2026-12-20T10:00:00Z","task_contract":{"type":"object"},"deliverer":"connector","measured_at":"2026-12-20T10:00:00Z","presence":"future_presence","presence_note":"focus \u003cdeep\u003e \u0026 quiet","presence_at":"2026-12-20T10:05:00Z"}]}`,
		},
		{
			name: "session_explicit_null_optionals",
			in: sessionJSON{
				ID:            13,
				SessionID:     13,
				Code:          "ef56g",
				WakeMode:      domain.WakeModePoll,
				RelaunchState: domain.RelaunchStateRestarted,
				Deliverer:     optNull[string](),
				MeasuredAt:    optNull[string](),
				Presence:      optNull[domain.PresenceState](),
				PresenceNote:  optNull[string](),
				PresenceAt:    optNull[string](),
			},
			want: `{"id":13,"session_id":13,"code":"ef56g","handle":"","name":"","agent_type":"","adapter":"","session_key":null,"pid":null,"machine":"","repo":"","role":"","wake_mode":"poll","relaunch_state":"restarted","started_at":"","last_seen_at":"","deliverer":null,"measured_at":null,"presence":null,"presence_note":null,"presence_at":null}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("bytes changed:\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}
