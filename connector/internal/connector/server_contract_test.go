package connector

// What the connector sends and reads, on the routes the server lists: the
// bodies it builds are held by the assertions of each test.

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func toWirePyJSON(t *testing.T, v any) any {
	t.Helper()
	switch v.(type) {
	case nil, map[string]any:
		return v
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := pyjson.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func toWirePlainJSON(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func accepted(t *testing.T, method, path string, body any) any {
	t.Helper()
	v3fake.Route(t, method, path)
	return toWirePyJSON(t, body)
}

func TestBuiltBodiesFollowServerContract(t *testing.T) {
	m := &Metrics{Model: s("m"), ContextUsed: i(1), ContextMax: i(2), InTurn: b(true), MeasuredAt: s("x"),
		Reasoning: s("max"), Nature: s(contract.NatureCumulative), State: s(contract.FailureState), Reason: s("r")}
	p, a := ToOrderedDeclaration(map[string]contract.State{
		"odea/session.busy.read": contract.Yes{Via: "x", Reliability: contract.Observed, Detail: "d"}})
	item := &Item{SessionID: i(1), Tool: "claude-code", Version: "1", Present: p, Missing: a, Metrics: m}
	back := pyjson.Obj(accepted(t, "PUT", "/api/v3/connector/sessions/metrics",
		pyjson.O("sessions", []any{item.View()})))
	sent := pyjson.Obj(pyjson.Obj(pyjson.List(back.Get("sessions"))[0]).Get("metrics"))
	if sent.Get("state") != "failed" || sent.Get("nature") != "cumulative" {
		t.Errorf("measurement values: %s", pyjson.Dumps(sent, -1))
	}

	activity := &SessionActivity{SessionID: i(1), WithActivity: true,
		Activity: contract.Activity{State: contract.ActivityWaiting, Detail: "d", Since: "x",
			PermissionTool: "Bash", PermissionDescription: "ls"},
		Tokens: &contract.Tokens{Input: 1, WithCacheWrite: true, WithRequests: true}}
	accepted(t, "PUT", "/api/v3/connector/activity", pyjson.O("sessions", []any{activity.View()}))
	activityWithoutOptionals := &SessionActivity{SessionID: i(1),
		Tokens: &contract.Tokens{Input: 1}}
	accepted(t, "PUT", "/api/v3/connector/activity", pyjson.O("sessions", []any{activityWithoutOptionals.View()}))

	reader := &fakeReader{}
	c := &Connector{QuotasS: 600, Providers: []contract.Provider{reader}}
	items, _, _ := c.itemsAndKeys(true, false)
	accepted(t, "PUT", "/api/v3/connector/tool-accounts", pyjson.O("tool_accounts", []any{items[0]}))

	launched := launchedData(&contract.LaunchedSession{Job: "j", Name: "n", Via: "v", SessionKey: "k", PID: 2, URL: "u"})
	tree := treeView(&contract.Tree{Path: "/a", Parent: "/", WithToApprove: true,
		Entries: []contract.DirEntry{{Name: "n", Path: "/a/n", Repository: true, WithToApprove: true}}})
	for _, data := range []any{launched, tree} {
		res := result("done", nil)
		res.Data = data
		accepted(t, "POST", "/api/v3/connector/actions/7/result", res)
	}
}

// inMemory answers the calls of a connector without a server.
type inMemory func(*http.Request) (*http.Response, error)

func (f inMemory) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCallsFollowServerContract(t *testing.T) {
	sent := make(chan any, 4)
	// a scheme can only be registered once on a transport: a fresh one.
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		var body any
		_ = json.NewDecoder(r.Body).Decode(&body)
		sent <- accepted(t, r.Method, r.URL.RequestURI(), body)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	}))
	c := &Connector{Journal: func(string) {}, token: "t", URL: "memory://odea.invalid"}
	if err := c.reportReconnection("f1", reconnectStepBody{Step: "failed", Message: s("m")}); err != nil {
		t.Fatal(err)
	}
	c.ReportOutOfCredit("anthropic", "week", time.Now(), "d")
	var bodies []map[string]any
	for len(bodies) < 2 {
		select {
		case b := <-sent:
			m, _ := b.(map[string]any)
			bodies = append(bodies, m)
		case <-time.After(5 * time.Second):
			t.Fatalf("calls: %v", bodies)
		}
	}
	if bodies[0]["step"] != "failed" || bodies[1]["window"] != "week" {
		t.Errorf("translated back: %v", bodies)
	}
}

func TestPermissionFollowsServerContract(t *testing.T) {
	var calls []string
	var declared map[string]any
	p := &Permissions{
		Identifier: func(int, bool) (int64, string, error) { return 3, "claude-code", nil },
		Call: rawPermissionCall(func(method, path string, body any, _ time.Duration) (any, error) {
			calls = append(calls, method+" "+path)
			if method == "PUT" {
				v3fake.Route(t, method, path)
				declared, _ = toWirePlainJSON(t, body).(map[string]any)
				return nil, nil
			}
			decision, reason, digest := apiv3.PermissionDecisionAllow, "m", "h"
			return v3fake.Reply(t, method+" "+path, apiv3.PermissionAnswerResponse{
				State: apiv3.PermissionRequestStateAllowed, Decision: &decision, Reason: &reason, InputSHA256: &digest}), nil
		}),
	}
	shim, other := net.Pipe()
	defer shim.Close()
	defer other.Close()
	out := p.handle(PermissionRequest{Signal: &PermissionSignalPayload{
		RequestID: json.RawMessage(`"d1"`),
		ToolName:  json.RawMessage(`"Bash"`),
		Options:   json.RawMessage(`["allow","deny"]`),
		ExpiresOn: json.RawMessage(fmt.Sprintf("%q", time.Now().Add(time.Minute).Format(time.RFC3339Nano))),
	}}, 10, true, shim)
	if got := pyjson.Dumps(toWirePyJSON(t, out), -1); !strings.Contains(got,
		`"decision": "allow", "reason": "m", "input_sha256": "h", "state": "allowed"`) {
		t.Errorf("local reply: %s", got)
	}
	if declared["type"] != "tool" || declared["tool"] != "Bash" {
		t.Errorf("declared: %v", declared)
	}
	if got := strings.Join(calls, " | "); !strings.HasPrefix(got,
		"PUT /api/v3/connector/permissions | GET /api/v3/connector/permissions/d1/answer?wait=") {
		t.Errorf("calls: %s", got)
	}
}

func rawPermissionCall(fake func(method, path string, body any, timeout time.Duration) (any, error)) func(string, string, any, time.Duration) (json.RawMessage, error) {
	return func(method, path string, body any, timeout time.Duration) (json.RawMessage, error) {
		answer, err := fake(method, path, body, timeout)
		if err != nil || answer == nil {
			return nil, err
		}
		return json.Marshal(answer)
	}
}
