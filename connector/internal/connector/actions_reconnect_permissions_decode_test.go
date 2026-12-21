package connector

import (
	"encoding/json"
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
		vc             any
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
			vc:             "4",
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
			vc:             "5",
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
			vc:             "6",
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
			if tc.wantCfgChanged && pyjson.Equal(cfg, tc.vc) {
				t.Fatalf("expected config change from %#v to %#v", tc.vc, cfg)
			}
			if tc.wantHasCfg && !tc.wantCfgChanged && tc.vc != nil && !pyjson.Equal(cfg, tc.vc) {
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
			name:     "wrong_type_falls_back_to_pyjson",
			raw:      `{"flow":{"id":"f-3","machine_id":"bad","tool":"claude-code","step":"code","code":123456}}`,
			wantOK:   true,
			wantID:   "f-3",
			wantStep: apiv3.ReconnectStepCode,
			wantTool: "claude-code",
			wantCode: "123456",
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
			state, m := decodePermissionAnswerResponse([]byte(tc.raw), parsed)
			if state != tc.wantState {
				t.Fatalf("state = %q, want %q", state, tc.wantState)
			}
			p := &Permissions{}
			out := p.rep(m)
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
	out := p.handle(map[string]any{"signal": map[string]any{
		"request_id": "d1",
		"tool_name":  "Bash",
		"options":    []any{"allow", "deny"},
		"expires_on": time.Now().Add(time.Minute).Format(time.RFC3339Nano),
	}}, 10, true, shim)
	dumped := pyjson.Dumps(out, -1)
	if !strings.Contains(dumped, `"decision": "allow", "reason": "approved", "input_sha256": "h1", "state": "allowed"`) {
		t.Fatalf("unexpected permission handle output: %s", dumped)
	}
}
