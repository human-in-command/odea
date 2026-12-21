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
	"odea/connector/internal/pyjson"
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
	raw := map[string]any{
		"key":        "k1",
		"name":       "n1",
		"source":     "conv-1",
		"repository": "/repo",
		"cwd":        "/repo/sub",
	}
	obj, err := adapted(raw, 4242, true)
	if err != nil {
		t.Fatalf("adapted error: %v", err)
	}
	if got.Signal.Key != "k1" || got.Signal.Name != "n1" || got.Signal.Source != "conv-1" ||
		got.Signal.Repository != "/repo" || got.Signal.Cwd != "/repo/sub" ||
		got.PeerPID != 4242 || !got.HasPID {
		t.Fatalf("unexpected SignalRequest: %+v", got)
	}
	wantJSON := `{"code": 0, "output": "", "allowed": true, "reason": "ok", "subagent": false, "messages": "hi", "hand": "h1"}`
	if gotJSON := pyjson.Dumps(obj, -1); gotJSON != wantJSON {
		t.Fatalf("reply JSON = %s, want %s", gotJSON, wantJSON)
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
	raw := map[string]any{
		"kind":         "hook_error",
		"severity":     "warn",
		"session_code": "abcde",
		"agent":        "agent@box-1",
		"tool":         "gemini",
		"message":      "shim failed",
		"details": map[string]any{
			"exit_code": float64(2),
			"phase":     "pre_tool",
		},
	}
	reply, err := handler(raw, 0, false)
	if err != nil {
		t.Fatalf("incidentSignalHandler error: %v", err)
	}
	if reply == nil || reply.Get("output") != "ok" {
		t.Fatalf("unexpected reply: %v", reply)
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
	if got.Details["exit_code"] != float64(2) || got.Details["phase"] != "pre_tool" {
		t.Fatalf("unexpected details: %+v", got.Details)
	}
}
