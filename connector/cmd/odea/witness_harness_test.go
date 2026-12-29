package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/config"
	"odea/connector/internal/connector"
	"odea/connector/internal/grammar"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

type witness struct {
	status       int
	answer, sent string
	routes       map[string]string
	run          func(command, args, body string, asJSON bool) string
}

func newWitness(t *testing.T) *witness {
	t.Helper()
	odea := &witness{}
	before := api.Transport
	t.Cleanup(func() { api.Transport = before })
	transport := &http.Transport{}
	transport.RegisterProtocol("memory", usageRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		code, answer := odea.status, odea.answer
		if request.URL.Path == "/api/v3/connector/sessions" {
			code, answer = 200, `{"sessions":[{"session_id":7,"code":"ab2cd","handle":"pal@host","agent_type":"claude-code"}]}`
		} else if routed, found := odea.routes[request.URL.Path]; found {
			code, answer = 200, routed
		} else {
			odea.sent = request.Method + " " + request.URL.RequestURI()
			if request.Body != nil {
				sentBody, _ := io.ReadAll(request.Body)
				odea.sent += " " + strings.TrimSpace(string(sentBody))
			}
		}
		return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(answer))}, nil
	}))
	api.Transport = transport

	words, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	machineConnector := connector.New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(string) {})
	service := newOperationsService(machineConnector, words, state.Paths{State: t.TempDir()}, nil, func(string) {})
	odea.run = func(command, args, body string, asJSON bool) string {
		request := map[string]any{"v": words.Protocol, "command": command, "session": "ab2cd",
			"args": json.RawMessage(args), "json": asJSON}
		if body != "" {
			request["body"] = body
		}
		raw, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Output string `json:"output"`
		}
		if err := json.Unmarshal(service.Handle(raw, 0, false), &got); err != nil {
			t.Fatal(err)
		}
		return got.Output
	}
	return odea
}
