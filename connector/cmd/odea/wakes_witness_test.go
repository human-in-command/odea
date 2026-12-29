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

// The witness of the wake-up commands (#2029): from the bytes Odea answers to
// the bytes `odea` prints, with and without --json.
func TestWakeCommandsOutputWitness(t *testing.T) {
	var status int
	var answer, sent string
	before := api.Transport
	defer func() { api.Transport = before }()
	transport := &http.Transport{}
	transport.RegisterProtocol("memory", usageRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		code, body := status, answer
		if request.URL.Path == "/api/v3/connector/sessions" {
			code, body = 200, `{"sessions":[{"session_id":7,"code":"ab2cd","handle":"pal@host","agent_type":"claude-code"}]}`
		} else {
			sent = request.Method + " " + request.URL.RequestURI()
			if request.Body != nil {
				sentBody, _ := io.ReadAll(request.Body)
				sent += " " + strings.TrimSpace(string(sentBody))
			}
		}
		return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}))
	api.Transport = transport

	words, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	machineConnector := connector.New(&config.MachineConfig{URL: "memory://odea.invalid"}, "tok", machine.LocalePath(), func(string) {})
	service := newOperationsService(machineConnector, words, state.Paths{State: t.TempDir()}, nil, func(string) {})

	const list = `{"thread_id":88,"items":[{"state":"active","number":1,"id":4,"thread_id":88,"body":"watch <run> & \"report\" é\u2028next \\u2028 kept","next_label":"20:40","cadence":"every 20 min","times":2,"max_times":9,"set_by":"pal@host","unlisted":{"z":1,"a":[]}},` +
		`{"id":5,"thread_id":88,"number":2,"body":"t","state":"withdrawn","end_reason":"removed","cadence":"once","times":0,"max_times":1,"withdrawn_by":"pal@host"}]}` + "\n"
	const listText = "#1 · next 20:40 · every 20 min · 2/9 done · set by pal@host : watch <run> & \"report\" é next \\u2028 kept\n" +
		"#2 withdrawn (removed) · once · 0/1 done · withdrawn by pal@host : t"
	const listJSON = "{\n \"thread_id\": 88,\n \"items\": [\n  {\n   \"state\": \"active\",\n   \"number\": 1,\n   \"id\": 4,\n   \"thread_id\": 88,\n" +
		"   \"body\": \"watch <run> & \\\"report\\\" é\\u2028next \\\\u2028 kept\",\n   \"next_label\": \"20:40\",\n   \"cadence\": \"every 20 min\",\n" +
		"   \"times\": 2,\n   \"max_times\": 9,\n   \"set_by\": \"pal@host\",\n   \"unlisted\": {\n    \"z\": 1,\n    \"a\": []\n   }\n  },\n" +
		"  {\n   \"id\": 5,\n   \"thread_id\": 88,\n   \"number\": 2,\n   \"body\": \"t\",\n   \"state\": \"withdrawn\",\n" +
		"   \"end_reason\": \"removed\",\n   \"cadence\": \"once\",\n   \"times\": 0,\n   \"max_times\": 1,\n   \"withdrawn_by\": \"pal@host\"\n  }\n ]\n}"
	const created = `{"line":"wake-up 1 set in thread 88","system_message_id":812,"wakeup":{"id":4}}`
	const removed = `{"thread_id":88,"number":3,"removed":true,"system_message_id":813}`
	const unreadable = "refusal agora_unreachable: unreadable response from Odea (expected JSON) → retry in a minute; " +
		"if it does not come back, tell the machine's owner outside Odea"
	const notObject = "refusal connector_error: AttributeError in \"wakes\" → retry; if it comes back, tell the machine's owner"

	for _, tc := range []struct {
		name, command, args string
		json                bool
		status              int
		answer, sent, want  string
	}{
		{"list", "wakes", `{"thread":88,"all":true}`, false, 200, list, "GET /api/v3/threads/88/wakeups?all=true", listText},
		{"list json", "wakes", `{"thread":88}`, true, 200, list, "GET /api/v3/threads/88/wakeups", listJSON},
		{"empty list", "wakes", `{"thread":88}`, false, 200, `{"thread_id":88,"items":[]}`, "", "no active wake-up in thread 88"},
		{"no body", "wakes", `{"thread":88}`, false, 200, "", "", "no active wake-up in thread 88"},
		{"no body json", "wakes", `{"thread":88}`, true, 200, " \n", "", "{}"},
		{"null json", "wakes", `{"thread":88}`, true, 200, "null", "", "{}"},
		{"empty object json", "wakes", `{"thread":88}`, true, 200, "{ }", "", "{}"},
		{"older server", "wakes", `{"thread":88}`, false, 200, `{"items":[null,{"number":"3","body":"b","state":"done","cadence":"once","times":1,"max_times":1}]}`, "", "#3 done · once · 1/1 done : b"},
		{"not an object", "wakes", `{"thread":88}`, false, 200, `[1]`, "", notObject},
		{"not json", "wakes", `{"thread":88}`, false, 200, `<html>`, "", unreadable},
		{"two values", "wakes", `{"thread":88}`, true, 200, `{} {}`, "", unreadable},
		{"set", "wake", `{"thread":88,"text":"watch <run>","in":"20m","every":"20m","times":3}`, false, 201, created,
			`POST /api/v3/threads/88/wakeups {"body":"watch <run>","in":"20m","every_interval":"20m","times":3}`, "ok wake-up 1 set in thread 88"},
		{"set json", "wake", `{"thread":88,"text":"t","at":"09/10 14:00"}`, true, 201, created,
			`POST /api/v3/threads/88/wakeups {"body":"t","at":"09/10 14:00"}`,
			"{\n \"line\": \"wake-up 1 set in thread 88\",\n \"system_message_id\": 812,\n \"wakeup\": {\n  \"id\": 4\n }\n}"},
		{"remove", "remove-wake", `{"thread":88,"n":3}`, false, 200, removed, "DELETE /api/v3/threads/88/wakeups/3", "ok wake-up 3 of thread 88 removed"},
		{"remove json", "remove-wake", `{"thread":88,"n":3}`, true, 200, removed, "",
			"{\n \"thread_id\": 88,\n \"number\": 3,\n \"removed\": true,\n \"system_message_id\": 813\n}"},
		{"refused", "wake", `{"thread":88,"text":"t","at":"01/10 10:00"}`, true, 422, `{"error":"invalid_field","why":"already past","what_to_do":"give a later time"}`, "",
			"refusal invalid_field: already past → give a later time"},
	} {
		status, answer, sent = tc.status, tc.answer, ""
		raw, err := json.Marshal(map[string]any{"v": words.Protocol, "command": tc.command, "session": "ab2cd",
			"args": json.RawMessage(tc.args), "json": tc.json})
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Output string `json:"output"`
		}
		if err := json.Unmarshal(service.Handle(raw, 0, false), &got); err != nil {
			t.Fatal(err)
		}
		if got.Output != tc.want {
			t.Errorf("%s: output\n got %q\nwant %q", tc.name, got.Output, tc.want)
		}
		if tc.sent != "" && sent != tc.sent {
			t.Errorf("%s: request\n got %s\nwant %s", tc.name, sent, tc.sent)
		}
	}
}
