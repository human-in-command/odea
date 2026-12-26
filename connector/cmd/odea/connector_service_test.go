package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/cmdusage"
	"odea/connector/internal/config"
	"odea/connector/internal/connector"
	"odea/connector/internal/contract"
	"odea/connector/internal/incidents"
	"odea/connector/internal/machine"
	"odea/connector/internal/sessionsecrets"
	"odea/connector/internal/state"
	"odea/connector/internal/tools"
	"odea/connector/internal/update"
	"odea/connector/internal/version"
)

type usageRoundTripFunc func(*http.Request) (*http.Response, error)

func (f usageRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCommandUsageAcceptedDecodeTolerance(t *testing.T) {
	resp, ok := decodeCommandUsageAccepted([]byte(`{"accepted":3,"extra":true}`))
	if !ok || resp.Accepted != 3 {
		t.Fatalf("decodeCommandUsageAccepted = (%+v, %v)", resp, ok)
	}
	if _, ok := decodeCommandUsageAccepted(nil); ok {
		t.Fatal("expected false on empty payload")
	}
	if _, ok := decodeCommandUsageAccepted([]byte(`{"accepted":"bad"}`)); ok {
		t.Fatal("expected false on invalid type")
	}

	before := api.Transport
	tr := &http.Transport{}
	tr.RegisterProtocol("memory", usageRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v3/connector/usage" {
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"accepted":1}`)),
		}, nil
	}))
	api.Transport = tr
	defer func() { api.Transport = before }()

	c := connector.New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(string) {})
	col := newUsageCollector(c)
	if err := col.Send([]cmdusage.Total{{Session: 1, Command: "threads", Outcome: "ok", Uses: 1}}); err != nil {
		t.Fatalf("newUsageCollector Send: %v", err)
	}
}

func TestAdaptSignalFuncSocketMap(t *testing.T) {
	var got contract.SignalRequest
	allowed := true
	subagent := false
	adapted := adaptSignalFunc(func(req contract.SignalRequest) (contract.SignalReply, error) {
		got = req
		return contract.SignalReply{
			Code:           0,
			Output:         "",
			Allowed:        &allowed,
			IncludeAllowed: true,
			Reason:         "ok",
			Subagent:       &subagent,
			Messages:       "hi",
			WithMessages:   true,
			Hand:           "h1",
			WithHand:       true,
		}, nil
	})
	raw := json.RawMessage(`{"key":"k1","name":"n1","source":"conv-1","repository":"/repo","cwd":"/repo/sub"}`)
	gotBytes, err := adapted(raw, 4242, true)
	if err != nil {
		t.Fatalf("adapted error: %v", err)
	}
	if got.Signal.Key != "k1" || got.Signal.Name != "n1" || got.Signal.Source != "conv-1" ||
		got.Signal.Repository != "/repo" || got.Signal.Cwd != "/repo/sub" ||
		got.PeerPID != 4242 || !got.HasPID {
		t.Fatalf("unexpected SignalRequest: %+v", got)
	}
	wantJSON := `{"code":0,"output":"","allowed":true,"reason":"ok","subagent":false,"messages":"hi","hand":"h1"}`
	if string(gotBytes) != wantJSON {
		t.Fatalf("reply JSON = %s, want %s", string(gotBytes), wantJSON)
	}

	nullAllowed := adaptSignalFunc(func(contract.SignalRequest) (contract.SignalReply, error) {
		return contract.SignalReply{Code: 0, Output: "", IncludeAllowed: true, Allowed: nil, WithMessages: true, Messages: ""}, nil
	})
	nullBytes, err := nullAllowed(nil, 0, false)
	if err != nil {
		t.Fatalf("nullAllowed error: %v", err)
	}
	if string(nullBytes) != `{"code":0,"output":"","allowed":null,"messages":""}` {
		t.Fatalf("nullAllowed JSON = %s", string(nullBytes))
	}
}

func TestIncidentSignalHandlerSocketMap(t *testing.T) {
	received := make(chan incidents.Incident, 1)
	tr := &http.Transport{}
	tr.RegisterProtocol("memory", usageRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		var inc incidents.Incident
		if err := json.NewDecoder(r.Body).Decode(&inc); err != nil {
			t.Errorf("decode incident: %v", err)
			return &http.Response{StatusCode: http.StatusBadRequest, Body: http.NoBody}, nil
		}
		received <- inc
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
	}))

	prev := incidents.Default()
	defer incidents.SetDefault(prev)
	rep := incidents.New("memory://odea.invalid", func() string { return "tok" }, "box-1")
	rep.HTTP = &http.Client{Transport: tr}
	incidents.SetDefault(rep)

	handler := incidentSignalHandler()
	raw := json.RawMessage(`{"kind":"hook_error","severity":"warn","session_code":"abcde","agent":"agent@box-1","tool":"gemini","message":"shim failed","details":{"exit_code":2,"phase":"pre_tool"}}`)
	reply, err := handler(raw, 0, false)
	if err != nil {
		t.Fatalf("incidentSignalHandler error: %v", err)
	}
	if string(reply) != `{"code":0,"output":"ok"}` {
		t.Fatalf("unexpected reply: %s", string(reply))
	}

	var got incidents.Incident
	select {
	case got = <-received:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for incident")
	}
	if got.Kind != "hook_error" || got.Severity != "warn" || got.SessionCode != "abcde" ||
		got.Agent != "agent@box-1" || got.Tool != "gemini" || got.Message != "shim failed" {
		t.Fatalf("unexpected incident: %+v", got)
	}
	var gotDetails struct {
		ExitCode float64 `json:"exit_code"`
		Phase    string  `json:"phase"`
	}
	if err := json.Unmarshal(got.Details, &gotDetails); err != nil {
		t.Fatalf("unmarshal details: %v", err)
	}
	if gotDetails.ExitCode != 2 || gotDetails.Phase != "pre_tool" {
		t.Fatalf("unexpected details: %s", string(got.Details))
	}
}

func TestNewUsageCollectorPayloadShape(t *testing.T) {
	var bodies []string
	before := api.Transport
	tr := &http.Transport{}
	tr.RegisterProtocol("memory", usageRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		bodies = append(bodies, string(raw))
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"accepted":2}`)),
		}, nil
	}))
	api.Transport = tr
	t.Cleanup(func() { api.Transport = before })

	c := connector.New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(string) {})
	col := newUsageCollector(c)
	if err := col.Send([]cmdusage.Total{
		{Key: cmdusage.Key{Session: 0, Command: "threads", Outcome: "ok", Error: "", LeMS: 0}, Uses: 1},
		{Key: cmdusage.Key{Session: 42, Command: "write", Outcome: "refused", Error: "conflict", LeMS: 250}, Uses: 3},
	}); err != nil {
		t.Fatalf("Send non-empty: %v", err)
	}
	if err := col.Send([]cmdusage.Total{}); err != nil {
		t.Fatalf("Send empty: %v", err)
	}
	if len(bodies) != 2 {
		t.Fatalf("got %d requests, want 2", len(bodies))
	}
	wantFirst := `{"totals":[{"session_id":0,"command":"threads","outcome":"ok","error":"","le_ms":0,"uses":1},{"session_id":42,"command":"write","outcome":"refused","error":"conflict","le_ms":250,"uses":3}]}`
	if got := strings.TrimSuffix(bodies[0], "\n"); got != wantFirst {
		t.Fatalf("first body = %q, want %q", bodies[0], wantFirst)
	}
	wantEmpty := `{"totals":[]}`
	if got := strings.TrimSuffix(bodies[1], "\n"); got != wantEmpty {
		t.Fatalf("empty body = %q, want %q", bodies[1], wantEmpty)
	}
}

func TestDecodeSignalFieldsWireCompatibility(t *testing.T) {
	if got := decodeSignalFields(nil); got != (socketSignalFields{}) {
		t.Fatalf("nil = %+v, want zero", got)
	}
	if got := decodeSignalFields(json.RawMessage(`null`)); got != (socketSignalFields{}) {
		t.Fatalf("null = %+v, want zero", got)
	}
	fromRaw := decodeSignalFields(json.RawMessage(`{"reason":"update 0.2.0","key":"k1","name":"n1","source":"src","repository":"/repo","cwd":"/repo/sub","unknown":123}`))
	want := socketSignalFields{
		Reason:     "update 0.2.0",
		Key:        "k1",
		Name:       "n1",
		Source:     "src",
		Repository: "/repo",
		Cwd:        "/repo/sub",
	}
	if fromRaw != want {
		t.Fatalf("raw=%+v want=%+v", fromRaw, want)
	}
	partial := decodeSignalFields(json.RawMessage(`{"reason":999,"key":"k2"}`))
	if partial.Reason != "" || partial.Key != "k2" {
		t.Fatalf("partial non-string = %+v", partial)
	}
	var gotReq contract.SignalRequest
	adapted := adaptSignalFunc(func(req contract.SignalRequest) (contract.SignalReply, error) {
		gotReq = req
		return contract.SignalReply{Code: 0, Output: "ok"}, nil
	})
	if _, err := adapted(json.RawMessage(`{"key":"k3","name":"n3","source":"s3","repository":"/r","cwd":"/c"}`), 9, true); err != nil {
		t.Fatalf("adaptSignalFunc raw: %v", err)
	}
	if gotReq.Signal.Key != "k3" || gotReq.Signal.Name != "n3" || gotReq.Signal.Source != "s3" ||
		gotReq.Signal.Repository != "/r" || gotReq.Signal.Cwd != "/c" || gotReq.PeerPID != 9 || !gotReq.HasPID {
		t.Fatalf("unexpected SignalRequest from raw JSON: %+v", gotReq)
	}
}

func TestServiceDeliveryWiresSecretsAndUpdateTrial(t *testing.T) {
	ch := state.For(t.TempDir(), "linux")
	c := connector.New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(string) {})
	c.Secrets = sessionsecrets.Open(sessionsecrets.Config{Path: ch.Secrets})
	noDelivery := false
	_, welcome, _ := serviceDelivery(c, &config.MachineConfig{Delivery: &noDelivery}, ch, func(string) {})
	if welcome.Secrets != c.Secrets {
		t.Fatal("welcome.Secrets not wired to connector store")
	}
	if welcome.UpdateOnTrial == nil {
		t.Fatal("welcome.UpdateOnTrial not wired")
	}
	if welcome.UpdateOnTrial() {
		t.Fatal("expected not on trial without maj.json")
	}
	if err := update.Write(ch.Update, update.State{Trial: version.Version, Previous: "1.2.0"}); err != nil {
		t.Fatal(err)
	}
	if !welcome.UpdateOnTrial() {
		t.Fatal("expected on trial when maj.json lists current version unready")
	}
	if err := update.MarkReady(ch); err != nil {
		t.Fatal(err)
	}
	if welcome.UpdateOnTrial() {
		t.Fatal("expected trial to end after MarkReady")
	}
}

type proofCheckTool struct {
	contract.Tool
	read func(tool, key string, sid int64) string
}

func (*proofCheckTool) Name() string { return "proof-check" }

func (p *proofCheckTool) WireSessionProof(f func(tool, key string, sid int64) string) { p.read = f }

func TestWireToolsToConnectorWiresSessionProof(t *testing.T) {
	ch := state.For(t.TempDir(), "linux")
	store := sessionsecrets.Open(sessionsecrets.Config{Path: ch.Secrets})
	if _, err := store.Prepare("pi", "pi-wire-1"); err != nil {
		t.Fatal(err)
	}
	entry, _, _ := store.ByKey("pi", "pi-wire-1")
	c := connector.New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(string) {})
	c.Secrets = store
	custom := &proofCheckTool{}
	c.Tools = append(tools.All(machine.LocalePath(), nil, nil), custom)
	noDelivery := false
	_, welcome, _ := serviceDelivery(c, &config.MachineConfig{Delivery: &noDelivery}, ch, func(string) {})
	wireToolsToConnector(c, welcome)
	if custom.read == nil || custom.read("pi", "pi-wire-1", 0) != entry.Proof.Reveal() {
		t.Fatal("wireToolsToConnector did not wire SessionProofByConnector")
	}
	for _, o := range c.Tools {
		switch o.Name() {
		case "cursor-agent", "dsh", "gemini", "grok", "opencode", "pi", "vibe":
			if _, ok := o.(contract.SessionProofByConnector); !ok {
				t.Fatalf("%s does not implement contract.SessionProofByConnector", o.Name())
			}
		}
	}
}
