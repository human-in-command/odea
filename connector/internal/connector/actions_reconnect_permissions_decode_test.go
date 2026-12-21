package connector

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func TestConnectorActionsDecodeTolerance(t *testing.T) {
	cases := []struct {
		name           string
		raw            string
		vc             configVersion
		wantHasCfg     bool
		wantCfgChanged bool
		wantServed     string
		wantCount      int
		wantFirstID    string
		wantFirstType  string
	}{
		{
			name: "canonical_with_unknown_enums_and_extra_fields",
			raw: `{
				"actions":[{
					"id":42,
					"type":"odea/host.session.spawn",
					"target_session_id":null,
					"target_installation_id":7,
					"target_tool_account_id":null,
					"requester_kind":"future_kind",
					"requester_handle":"alice@sentinel",
					"origin_thread_id":99,
					"depth":1,
					"state":"future_state",
					"parameters":{"tool":"claude-code","folder":"/repo"},
					"result":null,
					"requested_at":"2026-12-20T10:00:00Z",
					"finished_at":null,
					"attached_docs":[{"id":12,"title":"Brief","access_mode":"read"}],
					"task_contract":{"output_schema":{"type":"object","required":["ok"]}},
					"extra_action_field":1
				}],
				"items":[],
				"server_time":"2026-12-20T10:00:01Z",
				"configuration":"5",
				"served_version":"0.1.94",
				"extra":true
			}`,
			vc:             configVersionFromString("4"),
			wantHasCfg:     true,
			wantCfgChanged: true,
			wantServed:     "0.1.94",
			wantCount:      1,
			wantFirstID:    "42",
			wantFirstType:  "odea/host.session.spawn",
		},
		{
			name:           "empty_actions_and_same_config",
			raw:            `{"actions":[],"items":[],"server_time":"2026-12-20T10:00:01Z","configuration":"5","served_version":null}`,
			vc:             configVersionFromString("5"),
			wantHasCfg:     true,
			wantCfgChanged: false,
			wantServed:     "",
			wantCount:      0,
		},
		{
			name:       "null_fields",
			raw:        `{"actions":null,"configuration":null,"served_version":null}`,
			wantHasCfg: false,
			wantServed: "",
			wantCount:  0,
		},
		{
			name:           "wrong_types_fall_back_to_pyjson",
			raw:            `{"actions":[{"id":"42","type":"odea/host.session.spawn","parameters":{"tool":"claude-code"}}],"configuration":7,"served_version":"0.1.95"}`,
			vc:             configVersionFromString("6"),
			wantHasCfg:     true,
			wantCfgChanged: true,
			wantServed:     "0.1.95",
			wantCount:      1,
			wantFirstID:    "42",
			wantFirstType:  "odea/host.session.spawn",
		},
		{
			name:          "zero_id_falls_back_to_pyjson",
			raw:           `{"actions":[{"id":0,"type":"odea/host.session.spawn","parameters":{}}]}`,
			wantCount:     1,
			wantFirstID:   "0",
			wantFirstType: "odea/host.session.spawn",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := pyjson.Load([]byte(tc.raw))
			if err != nil {
				t.Fatalf("pyjson.Load: %v", err)
			}
			cfg, hasCfg, served, actions := decodeConnectorActionsResponse([]byte(tc.raw), parsed)
			if hasCfg != tc.wantHasCfg {
				t.Fatalf("hasCfg = %v, want %v", hasCfg, tc.wantHasCfg)
			}
			if tc.wantCfgChanged && cfg.Equal(tc.vc) {
				t.Fatalf("expected config change from %#v to %#v", tc.vc, cfg)
			}
			if tc.wantHasCfg && !tc.wantCfgChanged && tc.vc.Truthy() && !cfg.Equal(tc.vc) {
				t.Fatalf("expected config match: got %#v, vc %#v", cfg, tc.vc)
			}
			if served != tc.wantServed {
				t.Fatalf("served = %q, want %q", served, tc.wantServed)
			}
			if len(actions) != tc.wantCount {
				t.Fatalf("actions len = %d, want %d", len(actions), tc.wantCount)
			}
			if tc.wantCount > 0 {
				id, _, _, typ, _ := actions[0].fields()
				if id != tc.wantFirstID || typ != tc.wantFirstType {
					t.Fatalf("first action = (%q, %q), want (%q, %q)", id, typ, tc.wantFirstID, tc.wantFirstType)
				}
			}
		})
	}
}

func TestHandleDecodedActionAndReportActionRoundTrip(t *testing.T) {
	root := machine.RealPath(t.TempDir())
	folder := filepath.Join(root, "ws")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	o := &launcherTool{}
	var postedPath string
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		postedPath = r.URL.Path
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(
				`{"action":{"id":51,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":7,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"a@m","origin_thread_id":10,"depth":0,"state":"done","parameters":{},"result":{"status":"done"},"requested_at":"2026-12-20T10:00:00Z","finished_at":"2026-12-20T10:00:01Z"}}`)),
		}, nil
	}))
	c := &Connector{
		Conf:          &config.MachineConfig{},
		Machine:       machine.LocalePath(),
		Tools:         []contract.Tool{o},
		Journal:       func(string) {},
		token:         "tok",
		URL:           "memory://odea.invalid",
		states:        map[string]string{o.Name(): "confirmed"},
		installations: map[string]*contract.Installation{o.Name(): {Binary: "/nulle/part/cursor-agent"}},
		repos:         map[string]repos{},
		rules:         &contract.Rules{Roots: []string{root}},
	}
	folderJSON, err := json.Marshal(folder)
	if err != nil {
		t.Fatal(err)
	}
	rawAction := []byte(`{"id":51,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":7,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"a@m","origin_thread_id":10,"depth":0,"state":"requested","parameters":{"tool":"cursor-agent","folder":` + string(folderJSON) + `,"name":"n","instruction":"Accueil"},"result":null,"requested_at":"2026-12-20T10:00:00Z","finished_at":null}`)
	_, _, _, actions := decodeConnectorActionsResponse([]byte(`{"actions":[`+string(rawAction)+`]}`), nil)
	if len(actions) != 1 {
		t.Fatalf("expected 1 decoded action, got %d", len(actions))
	}
	c.handleDecodedAction(actions[0])
	if postedPath != "/api/v3/connector/actions/51/result" {
		t.Fatalf("postedPath = %q, want /api/v3/connector/actions/51/result", postedPath)
	}
	if o.received == nil || o.received.Action != 51 {
		t.Fatalf("expected Launch with Action=51, got %+v", o.received)
	}
}

func TestReconnectDecodeTolerance(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantOK   bool
		wantID   string
		wantStep apiv3.ReconnectStep
		wantTool string
		wantCode string
	}{
		{
			name:     "canonical_code_step_with_extra",
			raw:      `{"flow":{"id":"f-1","machine_id":2,"tool":"claude-code","step":"code","url":"https://example.invalid","user_code":"ABCD","awaiting_code":true,"code":"secret-123","message":null,"created_at":"2026-12-20T10:00:00Z","updated_at":"2026-12-20T10:00:01Z","finished_at":null},"extra":1}`,
			wantOK:   true,
			wantID:   "f-1",
			wantStep: apiv3.ReconnectStepCode,
			wantTool: "claude-code",
			wantCode: "secret-123",
		},
		{
			name:     "unknown_step_preserved",
			raw:      `{"flow":{"id":"f-2","machine_id":2,"tool":"codex","step":"future_step","url":null,"user_code":null,"awaiting_code":false,"code":null,"message":null,"created_at":"2026-12-20T10:00:00Z","updated_at":"2026-12-20T10:00:01Z","finished_at":null}}`,
			wantOK:   true,
			wantID:   "f-2",
			wantStep: apiv3.ReconnectStep("future_step"),
			wantTool: "codex",
		},
		{
			name:   "null_flow",
			raw:    `{"flow":null}`,
			wantOK: false,
		},
		{
			name:   "empty_object_missing_flow",
			raw:    `{}`,
			wantOK: false,
		},
		{
			name:     "wrong_type_falls_back_to_pyjson",
			raw:      `{"flow":{"id":"f-3","machine_id":"bad","tool":"claude-code","step":"code","code":123456}}`,
			wantOK:   true,
			wantID:   "f-3",
			wantStep: apiv3.ReconnectStepCode,
			wantTool: "claude-code",
			wantCode: "123456",
		},
		{
			name:     "null_code_and_unknown_tool",
			raw:      `{"flow":{"id":"f-4","machine_id":2,"tool":"codex","step":"link","code":null,"extra":"x"}}`,
			wantOK:   true,
			wantID:   "f-4",
			wantStep: apiv3.ReconnectStepLink,
			wantTool: "codex",
			wantCode: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := pyjson.Load([]byte(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			got, ok := decodeReconnectFlowResponse([]byte(tc.raw), parsed)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			gotCode := ""
			if got.Code != nil {
				gotCode = *got.Code
			}
			if got.ID != tc.wantID || got.Step != tc.wantStep || got.Tool != tc.wantTool || gotCode != tc.wantCode {
				t.Fatalf("got = (%q, %q, %q, %q), want (%q, %q, %q, %q)",
					got.ID, got.Step, got.Tool, gotCode, tc.wantID, tc.wantStep, tc.wantTool, tc.wantCode)
			}
		})
	}

	stepResp, ok := decodeReconnectStepResponse([]byte(`{"ok":true,"flow":{"id":"f-1","machine_id":2,"tool":"claude-code","step":"link","url":"https://example.invalid","user_code":null,"awaiting_code":false,"code":null,"message":null,"created_at":"2026-12-20T10:00:00Z","updated_at":"2026-12-20T10:00:01Z","finished_at":null}}`))
	if !ok || !stepResp.OK || stepResp.Flow.Step != apiv3.ReconnectStepLink {
		t.Fatalf("decodeReconnectStepResponse = (%+v, %v)", stepResp, ok)
	}
}

func TestRotationDecodeAndRoundTripTolerance(t *testing.T) {
	cases := []struct {
		name        string
		raw         string
		wantRenewed bool
		wantToken   string
	}{
		{
			name:        "canonical_renewed",
			raw:         `{"renewed":true,"next_at":"2026-12-27T10:00:00Z","token":"agora2-newtok","extra":1}`,
			wantRenewed: true,
			wantToken:   "agora2-newtok",
		},
		{
			name:        "canonical_not_renewed",
			raw:         `{"renewed":false,"next_at":"2026-12-27T10:00:00Z"}`,
			wantRenewed: false,
		},
		{
			name:        "wrong_type_falls_back_to_pyjson",
			raw:         `{"renewed":1,"token":"agora2-legacy"}`,
			wantRenewed: true,
			wantToken:   "agora2-legacy",
		},
		{
			name:        "null_renewed_and_token",
			raw:         `{"renewed":null,"token":null}`,
			wantRenewed: false,
		},
		{
			name:        "renewed_true_with_null_token",
			raw:         `{"renewed":true,"next_at":"2026-12-27T10:00:00Z","token":null}`,
			wantRenewed: true,
			wantToken:   "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := pyjson.Load([]byte(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			renewed, tok := decodeRotationResponse([]byte(tc.raw), parsed)
			if renewed != tc.wantRenewed || tok != tc.wantToken {
				t.Fatalf("got (%v, %q), want (%v, %q)", renewed, tok, tc.wantRenewed, tc.wantToken)
			}
		})
	}

	tokPath := filepath.Join(t.TempDir(), "token")
	withMemoryConnectorEndpoint(t, http.MethodPost, "/api/v3/connector/rotation",
		`{"renewed":true,"next_at":"2026-12-27T10:00:00Z","token":"agora2-fresh123"}`,
		func(c *Connector, _ *[]string) {
			c.TokenPath = tokPath
			ok, err := c.Renew()
			if err != nil || !ok {
				t.Fatalf("Renew = (%v, %v)", ok, err)
			}
			if c.Token() != "agora2-fresh123" {
				t.Fatalf("Token = %q, want agora2-fresh123", c.Token())
			}
			disk, err := os.ReadFile(tokPath)
			if err != nil || strings.TrimSpace(string(disk)) != "agora2-fresh123" {
				t.Fatalf("token file = %q, err=%v", string(disk), err)
			}
		})
}

func TestPermissionsDecodeAndHTTPRoundTripTolerance(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		wantState apiv3.PermissionRequestState
		wantSub   string
	}{
		{
			name:      "canonical_allowed_with_extra",
			raw:       `{"request_id":"req-1","state":"allowed","decision":"allow","reason":"ok","input_sha256":"sha1","decided_at":"2026-12-20T10:00:01Z","extra":1}`,
			wantState: apiv3.PermissionRequestStateAllowed,
			wantSub:   `"decision": "allow", "reason": "ok", "input_sha256": "sha1", "state": "allowed"`,
		},
		{
			name:      "canonical_expired",
			raw:       `{"request_id":"req-1","state":"expired","decision":null,"reason":null,"input_sha256":null,"decided_at":null}`,
			wantState: apiv3.PermissionRequestStateExpired,
			wantSub:   `"state": "expired"`,
		},
		{
			name:      "wrong_type_falls_back_to_pyjson",
			raw:       `{"request_id":"req-1","state":"allowed","decision":"allow","reason":42,"input_sha256":"sha2"}`,
			wantState: apiv3.PermissionRequestStateAllowed,
			wantSub:   `"decision": "allow", "reason": 42, "input_sha256": "sha2", "state": "allowed"`,
		},
		{
			name:      "null_state_omits_state",
			raw:       `{"request_id":"req-1","state":null}`,
			wantState: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := pyjson.Load([]byte(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			state, ans := decodePermissionAnswerResponse([]byte(tc.raw), parsed)
			if state != tc.wantState {
				t.Fatalf("state = %q, want %q", state, tc.wantState)
			}
			p := &Permissions{}
			outBytes, err := json.Marshal(p.rep(ans))
			if err != nil {
				t.Fatal(err)
			}
			loadedOut, err := pyjson.Load(outBytes)
			if err != nil {
				t.Fatal(err)
			}
			out := pyjson.Obj(loadedOut)
			dumped := pyjson.Dumps(out, -1)
			if tc.wantSub != "" && !strings.Contains(dumped, tc.wantSub) {
				t.Fatalf("rep = %s, want substring %s", dumped, tc.wantSub)
			}
			if tc.wantState == "" && out.Has("state") {
				t.Fatalf("expected state omitted, got %s", dumped)
			}
		})
	}

	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		body := `{"ok":true,"id":8,"request_id":"d1","state":"open"}`
		if r.Method == http.MethodGet {
			body = `{"request_id":"d1","state":"allowed","decision":"allow","reason":"approved","input_sha256":"h1","decided_at":"2026-12-20T10:00:01Z"}`
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	}))
	c := &Connector{Journal: func(string) {}, token: "tok", URL: "memory://odea.invalid"}
	p := &Permissions{
		CallRaw: func(m, path string, body any, d time.Duration) ([]byte, any, error) {
			return c.CallRaw(m, path, body, d, 0)
		},
		Identifier: func(int, bool) (int64, string, error) { return 3, "claude-code", nil },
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
	outBytes, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	loadedOut, err := pyjson.Load(outBytes)
	if err != nil {
		t.Fatal(err)
	}
	dumped := pyjson.Dumps(loadedOut, -1)
	if !strings.Contains(dumped, `"decision": "allow", "reason": "approved", "input_sha256": "h1", "state": "allowed"`) {
		t.Fatalf("unexpected permission handle output: %s", dumped)
	}
}

func TestConnectorActionResultAndPutPermissionDecodeTolerance(t *testing.T) {
	t.Run("action_result", func(t *testing.T) {
		resp, ok := decodeConnectorActionResultResponse([]byte(`{"action":{"id":9,"type":"odea/host.session.spawn","target_session_id":null,"target_installation_id":1,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"a@m","origin_thread_id":2,"depth":0,"state":"done","parameters":{},"result":{"status":"done"},"requested_at":"2026-12-20T10:00:00Z","finished_at":"2026-12-20T10:00:01Z","extra":1},"extra_top":true}`))
		if !ok || resp.Action.ID != 9 || resp.Action.State != apiv3.ActionStateDone {
			t.Fatalf("decodeConnectorActionResultResponse = (%+v, %v)", resp, ok)
		}
		for _, bad := range [][]byte{nil, []byte(`{}`), []byte(`{"action":{"id":0}}`), []byte(`{"action":null}`), []byte(`{bad`)} {
			if _, ok := decodeConnectorActionResultResponse(bad); ok {
				t.Fatalf("expected false for %q", string(bad))
			}
		}
	})

	t.Run("put_permission", func(t *testing.T) {
		resp, ok := decodePutPermissionResponse([]byte(`{"ok":true,"id":42,"request_id":"req-9","state":"future_state","extra":1}`))
		if !ok || !resp.OK || resp.ID != 42 || resp.RequestID != "req-9" || resp.State != apiv3.PermissionRequestState("future_state") {
			t.Fatalf("decodePutPermissionResponse = (%+v, %v)", resp, ok)
		}
		for _, bad := range [][]byte{nil, []byte(`{}`), []byte(`{"request_id":null}`), []byte(`{"request_id":123}`), []byte(`{bad`)} {
			if _, ok := decodePutPermissionResponse(bad); ok {
				t.Fatalf("expected false for %q", string(bad))
			}
		}
	})

	t.Run("permissions_handle_signal_edge_cases", func(t *testing.T) {
		called := false
		p := &Permissions{
			CallRaw: func(string, string, any, time.Duration) ([]byte, any, error) {
				called = true
				return nil, nil, nil
			},
			Identifier: func(int, bool) (int64, string, error) { return 3, "claude-code", nil },
			Journal:    func(string) {},
		}
		for _, req := range []PermissionRequest{
			{},
			{Signal: nil},
			{Signal: &PermissionSignalPayload{RequestID: json.RawMessage(`""`), ExpiresOn: json.RawMessage(fmt.Sprintf("%q", time.Now().Add(time.Minute).Format(time.RFC3339Nano)))}},
			{Signal: &PermissionSignalPayload{RequestID: json.RawMessage(`"d1"`), ExpiresOn: json.RawMessage(`null`)}},
			{Signal: &PermissionSignalPayload{RequestID: json.RawMessage(`"d1"`), ExpiresOn: json.RawMessage(`"not-a-date"`)}},
			{Signal: &PermissionSignalPayload{RequestID: json.RawMessage(`"d1"`), Tool: json.RawMessage(`"codex"`), ExpiresOn: json.RawMessage(fmt.Sprintf("%q", time.Now().Add(time.Minute).Format(time.RFC3339Nano)))}},
		} {
			out := p.handle(req, 10, true, nil)
			if out == nil || out.Decision != nil || out.State != nil {
				t.Fatalf("expected empty reply for %+v, got %+v", req, out)
			}
		}
		if called {
			t.Fatal("expected no HTTP call for invalid/mismatched permission signals")
		}
	})
}

func TestPermissionsLongRawCommand(t *testing.T) {
	before := api.Transport
	api.Transport = &http.Transport{}
	defer func() { api.Transport = before }()
	api.Transport.RegisterProtocol("memory", inMemory(func(r *http.Request) (*http.Response, error) {
		body := `{"ok":true,"id":8,"request_id":"d1","state":"open"}`
		if r.Method == http.MethodGet {
			body = `{"request_id":"d1","state":"allowed","decision":"allow","reason":"approved","input_sha256":"h1"}`
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	}))

	c := &Connector{Journal: func(string) {}, token: "tok", URL: "memory://odea.invalid"}
	p := &Permissions{
		Protocol: 2,
		CallRaw: func(m, path string, body any, d time.Duration) ([]byte, any, error) {
			return c.CallRaw(m, path, body, d, 0)
		},
		Identifier: func(int, bool) (int64, string, error) { return 3, "claude-code", nil },
	}
	longFn := p.Long()

	emptyOut := longFn([]byte(`{bad json`), 10, true, nil)
	var emptyReply PermissionReply
	if err := json.Unmarshal(emptyOut, &emptyReply); err != nil {
		t.Fatalf("unmarshal empty reply: %v", err)
	}
	if emptyReply.Protocol != 2 || emptyReply.Code != 0 || emptyReply.Decision != nil {
		t.Fatalf("unexpected empty reply: %+v", emptyReply)
	}

	shim, other := net.Pipe()
	defer shim.Close()
	defer other.Close()
	reqBytes, err := json.Marshal(PermissionRequest{Signal: &PermissionSignalPayload{
		RequestID: json.RawMessage(`"d1"`),
		ToolName:  json.RawMessage(`"Bash"`),
		Options:   json.RawMessage(`["allow","deny"]`),
		ExpiresOn: json.RawMessage(fmt.Sprintf("%q", time.Now().Add(time.Minute).Format(time.RFC3339Nano))),
	}})
	if err != nil {
		t.Fatal(err)
	}
	outBytes := longFn(reqBytes, 10, true, shim)
	var reply PermissionReply
	if err := json.Unmarshal(outBytes, &reply); err != nil {
		t.Fatalf("unmarshal permission reply: %v", err)
	}
	if reply.Decision != "allow" || reply.Reason != "approved" || reply.InputSHA256 != "h1" || reply.State != "allowed" {
		t.Fatalf("unexpected long permission reply: %+v", reply)
	}
}
