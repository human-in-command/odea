package connector

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

// TestFlushTarget: the session a terminate action names, read from its
// parameters (key required, server id carried when present).
func TestFlushTarget(t *testing.T) {
	int64Ptr := func(v int64) *int64 { return &v }
	cases := []struct {
		name    string
		raw     string
		wantKey string
		wantSID *int64
		wantOK  bool
	}{
		{"spawn terminate: key and id", `{"session_key":"k1","session_id":7,"job":"j"}`, "k1", int64Ptr(7), true},
		{"spawn terminate: key only", `{"session_key":"k2","job":"j"}`, "k2", nil, true},
		{"outside launch: key, id and pid", `{"session_key":"k3","session_id":9,"pid":4242,"via":"pid"}`, "k3", int64Ptr(9), true},
		{"terminate by job only: nothing to flush", `{"job":"j"}`, "", nil, false},
		{"empty key: nothing to flush", `{"session_key":"","session_id":3}`, "", nil, false},
		{"malformed id: key alone", `{"session_key":"k4","session_id":"sept"}`, "k4", nil, true},
		{"null key: nothing to flush", `{"session_key":null,"session_id":3}`, "", nil, false},
		{"non-string key: nothing to flush", `{"session_key":123,"session_id":3}`, "", nil, false},
		{"null id: key alone", `{"session_key":"k5","session_id":null}`, "k5", nil, true},
		{"bool id: key alone", `{"session_key":"k6","session_id":true}`, "k6", nil, true},
		{"float id: key alone", `{"session_key":"k7","session_id":7.5}`, "k7", nil, true},
		{"unknown extra fields ignored", `{"session_key":"k8","session_id":8,"extra":"x"}`, "k8", int64Ptr(8), true},
	}
	for _, c := range cases {
		var params ActionParameters
		if err := json.Unmarshal([]byte(c.raw), &params); err != nil {
			t.Fatal(err)
		}
		key, sid, ok := flushTarget(params)
		sidEqual := (sid == nil) == (c.wantSID == nil) && (sid == nil || *sid == *c.wantSID)
		if ok != c.wantOK || key != c.wantKey || !sidEqual {
			t.Errorf("%s: (%q, %v, %v), want (%q, %v, %v)", c.name, key, sid, ok, c.wantKey, c.wantSID, c.wantOK)
		}
	}
}

// TestSessionIDOfKey: the server id of a session key among the served ones.
func TestSessionIDOfKey(t *testing.T) {
	list := []ServedSession{
		{Session: apiv3.Session{SessionID: 5, SessionKey: s("a")}, hasIntID: true, idKey: "5"},
		{Session: apiv3.Session{SessionID: 7, SessionKey: s("b")}, hasIntID: true, idKey: "7"},
		{Session: apiv3.Session{SessionID: 0, SessionKey: s("z")}, hasIntID: true, idKey: "0"},
		{Session: apiv3.Session{SessionKey: s("c")}}, // no id: not usable
	}
	cases := []struct {
		name     string
		sessions []ServedSession
		key      string
		want     int64
		wantOK   bool
	}{
		{"first match", list, "a", 5, true},
		{"second match", list, "b", 7, true},
		{"zero session_id", list, "z", 0, true},
		{"key without id", list, "c", 0, false},
		{"unknown key", list, "zz", 0, false},
		{"empty key", list, "", 0, false},
		{"no sessions", nil, "a", 0, false},
	}
	for _, c := range cases {
		got, ok := sessionIDOfKey(c.sessions, c.key)
		if ok != c.wantOK || got != c.want {
			t.Errorf("%s: (%d, %v), want (%d, %v)", c.name, got, ok, c.want, c.wantOK)
		}
	}
}

// TestServedSessions: the filter of the GET /api/v3/connector/sessions
// answer (same as ReadSessions).
func TestServedSessions(t *testing.T) {
	r := pyjson.O("sessions", []any{pyjson.O("session_id", 1), pyjson.O("session_key", "x"), 3, "noise"})
	got := servedSessions(nil, r)
	if len(got) != 1 {
		t.Fatalf("%d sessions kept, want 1", len(got))
	}
	if got[0].SessionID != 1 {
		t.Errorf("kept session: %d", got[0].SessionID)
	}
}

type stubActivityTool struct {
	mu           sync.Mutex
	activity     contract.Activity
	tokens       contract.Tokens
	onReadTokens func()
}

func (t *stubActivityTool) Name() string      { return "claude-code" }
func (t *stubActivityTool) ShortName() string { return "claude" }
func (t *stubActivityTool) Label() string     { return "Claude Code" }
func (t *stubActivityTool) DetectInstallation() (*contract.Installation, error) {
	return &contract.Installation{Tool: t.Name()}, nil
}
func (t *stubActivityTool) LocalSession(ref contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return &contract.LocalSession{Key: ref.SessionKey, Tool: t.Name()}, nil
}
func (t *stubActivityTool) Version(*contract.LocalSession) string { return "1.0" }
func (t *stubActivityTool) ReadActivity(*contract.LocalSession) (contract.Activity, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.activity, true, nil
}
func (t *stubActivityTool) ReadActivityCondition(*contract.LocalSession) string { return "" }
func (t *stubActivityTool) ReadTokens(*contract.LocalSession) (*contract.Tokens, error) {
	t.mu.Lock()
	tk := t.tokens
	hook := t.onReadTokens
	t.onReadTokens = nil
	t.mu.Unlock()
	if hook != nil {
		hook()
	}
	return &tk, nil
}
func (t *stubActivityTool) ReadTokensCondition(*contract.LocalSession) string { return "" }

// TestFlushSessionUsageInterleavedWithSessionsRound reproduces the handoff
// race where FlushSessionUsage runs while SessionsRound is in flight, and
// verifies that no stale or duplicate PUT /api/v3/connector/activity is sent,
// while a newer reading at flush time is never dropped.
func TestFlushSessionUsageInterleavedWithSessionsRound(t *testing.T) {
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()

	var putMu sync.Mutex
	var putBodies []string
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPut && r.URL.Path == "/api/v3/connector/sessions/metrics" {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"sessions":[{"session_id":7,"taken":true}]}`)),
			}, nil
		}
		if r.Method == http.MethodPut && r.URL.Path == "/api/v3/connector/activity" {
			b, _ := io.ReadAll(r.Body)
			putMu.Lock()
			putBodies = append(putBodies, string(b))
			putMu.Unlock()
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"sessions":[{"session_id":7,"taken":true}]}`)),
			}, nil
		}
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		return nil, nil
	}))

	tool := &stubActivityTool{
		activity: contract.Activity{State: contract.ActivityWorking},
		tokens:   contract.Tokens{Input: 100, Output: 20, WithCacheWrite: true, WithRequests: true, Requests: 1},
	}
	c := &Connector{
		Journal:    func(string) {},
		token:      "tok",
		URL:        "memory://odea.invalid",
		rules:      &contract.Rules{Sessions: true},
		Tools:      []contract.Tool{tool},
		states:     map[string]string{tool.Name(): "confirmed"},
		activities: map[string]activitySend{},
	}

	// While SessionsRound is reading the session, a handoff terminate triggers
	// FlushSessionUsage with newer state/tokens.
	tool.mu.Lock()
	tool.onReadTokens = func() {
		tool.mu.Lock()
		tool.activity = contract.Activity{State: contract.ActivityIdle}
		tool.tokens.Input = 120
		tool.tokens.Requests = 2
		tool.mu.Unlock()
		sid := int64(7)
		c.FlushSessionUsage(tool.Name(), "k1", &sid)
	}
	tool.mu.Unlock()

	sessions := []ServedSession{{
		Session:  apiv3.Session{SessionID: 7, SessionKey: s("k1"), AgentType: tool.Name()},
		hasIntID: true,
		idKey:    "7",
	}}
	if err := c.SessionsRound(sessions, Sent{}); err != nil {
		t.Fatalf("SessionsRound: %v", err)
	}

	putMu.Lock()
	gotCount := len(putBodies)
	var firstBody string
	if gotCount > 0 {
		firstBody = putBodies[0]
	}
	putMu.Unlock()
	if gotCount != 1 {
		t.Fatalf("PUT /activity count = %d, want 1 (bodies=%v)", gotCount, putBodies)
	}
	if !strings.Contains(firstBody, `"input":120`) && !strings.Contains(firstBody, `"input": 120`) {
		t.Fatalf("expected flushed newer tokens (120), got %s", firstBody)
	}

	// Flushing again with the exact same reading skips the duplicate send.
	sid := int64(7)
	c.FlushSessionUsage(tool.Name(), "k1", &sid)
	putMu.Lock()
	gotCount = len(putBodies)
	putMu.Unlock()
	if gotCount != 1 {
		t.Fatalf("PUT /activity count after identical flush = %d, want 1", gotCount)
	}

	// Flushing after new tokens arrived never drops the last reading.
	tool.mu.Lock()
	tool.tokens.Input = 150
	tool.tokens.Requests = 3
	tool.mu.Unlock()
	c.FlushSessionUsage(tool.Name(), "k1", &sid)
	putMu.Lock()
	gotCount = len(putBodies)
	var secondBody string
	if gotCount > 1 {
		secondBody = putBodies[1]
	}
	putMu.Unlock()
	if gotCount != 2 {
		t.Fatalf("PUT /activity count after updated flush = %d, want 2", gotCount)
	}
	if !strings.Contains(secondBody, `"input":150`) && !strings.Contains(secondBody, `"input": 150`) {
		t.Fatalf("expected updated tokens (150), got %s", secondBody)
	}
}

type stubTerminateTool struct {
	stubActivityTool
	got contract.TerminateTarget
}

func (s *stubTerminateTool) Terminate(target contract.TerminateTarget) (string, error) {
	s.got = target
	return "stopped", nil
}

func (s *stubTerminateTool) TerminateCondition(*contract.Installation) string { return "" }

func TestTerminateAfterFlushTolerance(t *testing.T) {
	cases := []struct {
		name   string
		params ActionParameters
		binary string
		want   contract.TerminateTarget
	}{
		{
			name: "bool true without_session and strings",
			params: ActionParameters{
				Job:            json.RawMessage(`"job-1"`),
				SessionKey:     json.RawMessage(`"sess-1"`),
				WithoutSession: json.RawMessage(`true`),
			},
			binary: "/usr/bin/tool",
			want:   contract.TerminateTarget{Job: "job-1", Binary: "/usr/bin/tool", SessionKey: "sess-1", WithoutSession: true},
		},
		{
			name: "numeric 1 without_session",
			params: ActionParameters{
				Job:            json.RawMessage(`"job-2"`),
				WithoutSession: json.RawMessage(`1`),
			},
			want: contract.TerminateTarget{Job: "job-2", WithoutSession: true},
		},
		{
			name: "string 1 without_session",
			params: ActionParameters{
				Job:            json.RawMessage(`"job-3"`),
				WithoutSession: json.RawMessage(`"1"`),
			},
			want: contract.TerminateTarget{Job: "job-3", WithoutSession: true},
		},
		{
			name: "null and non-string job/session_key ignored",
			params: ActionParameters{
				Job:            json.RawMessage(`123`),
				SessionKey:     json.RawMessage(`null`),
				WithoutSession: json.RawMessage(`0`),
			},
			want: contract.TerminateTarget{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tool := &stubTerminateTool{}
			c := &Connector{
				Journal: func(string) {},
				Tools:   []contract.Tool{tool},
			}
			oc := &config.ToolConfig{Binary: tc.binary}
			res, err := c.terminateAfterFlush(tool.Name(), tool, tc.params, oc)
			if err != nil || res != "stopped" {
				t.Fatalf("terminateAfterFlush = (%q, %v), want (\"stopped\", nil)", res, err)
			}
			if tool.got != tc.want {
				t.Fatalf("got %+v, want %+v", tool.got, tc.want)
			}
		})
	}
}

// Only an end that leaves nobody to take over stops what the session left: a
// handoff and a hibernation have a successor, and a reason that is absent or
// unknown stops nothing.
func TestStopsLeftoversByEndReason(t *testing.T) {
	want := map[apiv3.SessionEndReason]bool{apiv3.SessionEndStopRequested: true, apiv3.SessionEndFailed: true}
	for _, r := range apiv3.AllSessionEndReasons() {
		p := decodeActionParameters(json.RawMessage(`{"end_reason":"` + string(r) + `"}`))
		if got := terminateTarget(p, nil).StopLeftovers; got != want[r] {
			t.Errorf("%s: %v", r, got)
		}
	}
	for _, raw := range []string{`{}`, `{"end_reason":null}`, `{"end_reason":7}`, `{"end_reason":"other"}`} {
		if terminateTarget(decodeActionParameters(json.RawMessage(raw)), nil).StopLeftovers {
			t.Errorf("%s: stops", raw)
		}
	}
}
