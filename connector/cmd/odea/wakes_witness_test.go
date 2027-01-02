package main

import "testing"

// The witness of the wake-up commands (#2029): from the bytes Odea answers to
// the bytes `odea` prints, with and without --json.
func TestWakeCommandsOutputWitness(t *testing.T) {
	odea := newWitness(t)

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
		{"set seats", "wake", `{"thread":88,"text":"t","in":"10m","seat":["desk","billing"]}`, false, 201, created,
			`POST /api/v3/threads/88/wakeups {"body":"t","in":"10m","seats":["desk","billing"]}`, "ok wake-up 1 set in thread 88"},
		{"set self", "wake", `{"thread":88,"text":"t","in":"10m","self":true}`, false, 201, created,
			`POST /api/v3/threads/88/wakeups {"body":"t","in":"10m","self":true}`, "ok wake-up 1 set in thread 88"},
		{"remove", "remove-wake", `{"thread":88,"n":3}`, false, 200, removed, "DELETE /api/v3/threads/88/wakeups/3", "ok wake-up 3 of thread 88 removed"},
		{"remove json", "remove-wake", `{"thread":88,"n":3}`, true, 200, removed, "",
			"{\n \"thread_id\": 88,\n \"number\": 3,\n \"removed\": true,\n \"system_message_id\": 813\n}"},
		{"pause", "pause-wake", `{"thread":88,"n":3}`, false, 200, `{"wakeup":{"id":4,"thread_id":88,"number":3,"state":"active","paused":true}}`,
			"POST /api/v3/threads/88/wakeups/3/pause", "ok wake-up 3 of thread 88 paused"},
		{"resume", "resume-wake", `{"thread":88,"n":3}`, false, 200, `{"wakeup":{"id":4,"thread_id":88,"number":3,"state":"active"},"missed_report_message_id":777}`,
			"POST /api/v3/threads/88/wakeups/3/resume", "ok wake-up 3 of thread 88 resumed (missed report message #777)"},
		{"refused", "wake", `{"thread":88,"text":"t","at":"01/10 10:00"}`, true, 422, `{"error":"invalid_field","why":"already past","what_to_do":"give a later time"}`, "",
			"refusal invalid_field: already past → give a later time"},
	} {
		odea.status, odea.answer, odea.sent = tc.status, tc.answer, ""
		output := odea.run(tc.command, tc.args, "", tc.json)
		if output != tc.want {
			t.Errorf("%s: output\n got %q\nwant %q", tc.name, output, tc.want)
		}
		if tc.sent != "" && odea.sent != tc.sent {
			t.Errorf("%s: request\n got %s\nwant %s", tc.name, odea.sent, tc.sent)
		}
	}
}
