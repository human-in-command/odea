package connector

import (
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
)

func withMemorySessionsResponse(t *testing.T, raw string, fn func(*Connector)) {
	t.Helper()
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v3/connector/sessions" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(raw)),
		}, nil
	}))
	c := &Connector{Journal: func(string) {}, token: "tok", URL: "memory://odea.invalid"}
	fn(c)
}

func intPtr(v int) *int       { return &v }
func int64Ptr(v int64) *int64 { return &v }

func TestReadSessionsTolerance(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		wantRefs  []contract.SessionRef
		wantKey   string
		wantID    int64
		wantFound bool
	}{
		{
			name: "canonical_full_with_unknown_enums_and_extra_fields",
			raw: `{"machine":"m1","extra_top":1,"sessions":[{
				"id":42,"session_id":42,"code":"c1","handle":"a@m1#c1","name":"a",
				"agent_type":"claude-code","adapter":"claude-code","session_key":"k-42","pid":777,
				"machine":"m1","repo":"/r","role":"dev","wake_mode":"future_wake","relaunch_state":"future_relaunch",
				"started_at":"2026-12-20T09:00:00Z","last_seen_at":"2026-12-20T10:00:00Z",
				"task_contract":{"type":"object"},"deliverer":"connector","measured_at":"2026-12-20T10:00:00Z",
				"presence":"future_presence","presence_note":"hi","presence_at":"2026-12-20T10:00:00Z",
				"unknown_field":{"nested":true}
			}]}`,
			wantRefs: []contract.SessionRef{
				{SessionID: int64Ptr(42), SessionKey: "k-42", AgentType: "claude-code", PID: intPtr(777)},
			},
			wantKey:   "k-42",
			wantID:    42,
			wantFound: true,
		},
		{
			name: "absent_optional_fields",
			raw:  `{"sessions":[{"session_id":7}]}`,
			wantRefs: []contract.SessionRef{
				{SessionID: int64Ptr(7)},
			},
		},
		{
			name: "zero_null_and_bad_session_id",
			raw:  `{"sessions":[{"session_id":0,"session_key":"k-0"},{"session_id":null,"session_key":"k-null"},{"session_id":"bad","session_key":"k-bad"}]}`,
			wantRefs: []contract.SessionRef{
				{SessionID: int64Ptr(0), SessionKey: "k-0"},
				{SessionKey: "k-null"},
				{SessionKey: "k-bad"},
			},
			wantKey:   "k-0",
			wantID:    0,
			wantFound: true,
		},
		{
			name: "null_optional_fields",
			raw: `{"machine":null,"sessions":[{
				"session_id":8,"session_key":null,"agent_type":null,"pid":null,
				"wake_mode":null,"relaunch_state":null,"task_contract":null,
				"deliverer":null,"measured_at":null,"presence":null,"presence_note":null,"presence_at":null
			}]}`,
			wantRefs: []contract.SessionRef{
				{SessionID: int64Ptr(8)},
			},
		},
		{
			name:     "empty_and_null_sessions",
			raw:      `{"sessions":null}`,
			wantRefs: nil,
		},
		{
			name: "wrong_types_on_pid_deliverer_machine_do_not_break_read",
			raw: `{
				"machine":123,
				"sessions":[
					{"session_id":9,"session_key":"k-9","agent_type":"codex","pid":"not-an-int","deliverer":42,"wake_mode":99}
				]
			}`,
			wantRefs: []contract.SessionRef{
				{SessionID: int64Ptr(9), SessionKey: "k-9", AgentType: "codex"},
			},
			wantKey:   "k-9",
			wantID:    9,
			wantFound: true,
		},
		{
			name: "list_isolation_skips_noise_and_missing_session_id",
			raw: `{"sessions":[
				"noise",
				123,
				{"session_key":"no-id","agent_type":"gemini"},
				{"session_id":10,"session_key":"k-10","agent_type":"gemini","pid":101},
				{"session_id":11,"session_key":"k-11","agent_type":"claude-code","deliverer":false}
			]}`,
			wantRefs: []contract.SessionRef{
				{SessionID: int64Ptr(10), SessionKey: "k-10", AgentType: "gemini", PID: intPtr(101)},
				{SessionID: int64Ptr(11), SessionKey: "k-11", AgentType: "claude-code"},
			},
			wantKey:   "k-10",
			wantID:    10,
			wantFound: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withMemorySessionsResponse(t, tc.raw, func(c *Connector) {
				sessions, err := c.ReadSessions()
				if err != nil {
					t.Fatalf("ReadSessions error: %v", err)
				}
				var gotRefs []contract.SessionRef
				for _, s := range sessions {
					gotRefs = append(gotRefs, refOf(s))
				}
				if !reflect.DeepEqual(gotRefs, tc.wantRefs) {
					t.Fatalf("refs = %+v, want %+v", gotRefs, tc.wantRefs)
				}
				if err := c.SessionsRound(sessions, Sent{}); err != nil {
					t.Fatalf("SessionsRound error: %v", err)
				}
			})

			if tc.wantKey != "" {
				parsed, err := pyjson.Load([]byte(tc.raw))
				if err != nil {
					t.Fatalf("pyjson.Load: %v", err)
				}
				gotID, gotOK := sessionIDOfKey(servedSessions([]byte(tc.raw), parsed), tc.wantKey)
				if gotOK != tc.wantFound || gotID != tc.wantID {
					t.Fatalf("sessionIDOfKey(%q) = (%d, %v), want (%d, %v)",
						tc.wantKey, gotID, gotOK, tc.wantID, tc.wantFound)
				}
			}
		})
	}
}
