package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReadWriteCommandsOutputWitness(t *testing.T) {
	odea := newWitness(t)

	const list = `{"items":[{"id":88,"subject":"A \u003c subject","state":"open","tier":"fresh","participants_count":3,"open_requests":2,"goal":"ship \u0026 rest","goal_stale":true,"goal_date":"2001-02-03","score":0.00001},` +
		`{"id":89,"subject":"Old","state":"closed","participants_count":null,"goal":null},{"id":90,"subject":"Odd","participants_count":"4"},null],"total":9,"ratio":1E+2}`
	const owned = `{"items":[{"id":88,"subject":"A \u003c subject","state":"open","participants":[{},{}],"created_by":{"handle":"a@host","name":"a"},"entry":"participant","goal":"g \u003e h"},` +
		`{"id":89,"subject":"B","entry":"free","participants":[]},{"id":90,"subject":"C","entry":"request"},{"id":91,"subject":"D","entry":"team"}],"total":5,"score":0.00001}`
	const detail = `{"id":88,"subject":"","state":"open","tier":"fresh","created_at":"2001-02-03T10:00:00Z","created_by":null,"conclusion":"done \u0026 dusted","goal":"g \u003c h","goal_stale":true,"goal_date":"2001-02-03",` +
		`"mandate":{"holder":{"handle":"a@host","name":"a"},"mode":"lead"},"steps":{"version":"1","items":[{"id":1,"status":"ok","body":"first \u003c step"}]},` +
		`"participants":[{"handle":"a@host","name":"a","session_code":"aa1","session_role":"dev","presence":"active","session_ended_at":"2001-02-03T11:00:00Z"}],` +
		`"pending_invitations":[{"agent":"b@host","expires_at":"2001-02-03T12:00:00Z"},{"target_agent_name":"c","expire_le":"2001-02-03T13:00:00Z"}],` +
		`"decisions":[{"created_at":"2001-02-03T10:00:00Z","text":"d \u0026 e"}],"decisions_total":7,"me":{"participant":true},"share":0.00001}`
	const page = `{"items":[{"id":501,"thread_id":88,"author":{"handle":"a@host","name":"a"},"created_at":"2001-02-03T10:00:00Z","content":"hi \u003cthere\u003e 0.00001","for":{"for_me":true},"request":{"open":1,"text":"choose \u0026 go","statuses":[],"recipients":[]},"weight":0.00001},` +
		`{"id":502,"thread_id":88,"author":null,"created_at":"2001-02-03T11:00:00Z","content":"literal \\u003c kept"}],"has_more":true}`
	const single = `{"id":501,"thread":{"id":88,"subject":"A \u003c subject","state":"open"},"author":{"handle":"a@host","name":"a"},"created_at":"2001-02-03T10:00:00Z","content":"q?","for":{"for_me":true},` +
		`"request":{"open":0,"text":"pick","statuses":[],"recipients":[]},"reactions":[{"emoji":"👍","count":2,"actors":["a","b \u0026 c"]}],"answer":{"answered_at":"2001-02-03T11:00:00Z","answered_by":{"handle":"pal@host","name":"Pal"},"body":"yes","options":[1]},` +
		`"removal":{"removed_at":"2001-02-03T12:00:00Z","reason":"r \u003c s"},"score":0.00001}`
	const hidden = `{"id":501,"thread":{"id":88,"subject":"S"},"created_at":"2001-02-03T10:00:00Z","content":"","hidden":true}`
	const posted = `{"message":{"id":503,"thread_id":88,"content":"\u003cok\u003e","score":0.00001},"reminders":[{"rule":"goal","line":"add \u003c goal"}],"pending_delivery_note":"later \u0026 soon","unwoken_note":"bob sleeps"}`
	const flagged = `{"message_id":501,"already":true,"ratio":0.00001}`
	const reacted = `{"emoji":"👀","label":"eyes \u0026 more","change":true,"notified":true,"ratio":0.00001}`
	const refused = `{"error":"not_received","why":"unread \u003cmessages\u003e","what_to_do":"read them"}`

	for _, tc := range []struct {
		name, command, args, body string
		json                      bool
		status                    int
		answer, sent, want        string
	}{
		{"threads", "threads", `{}`, "", false, 200, list,
			"GET /api/v3/threads?state=open&limit=200",
			"\"A < subject\" (#88) fresh · 3 part. · 2 open request(s)\n  goal (set on 2001-02-03 — scope changed? odea goal 88 \"…\" or --confirm) : ship & rest\n\"Old\" (#89) closed · closed · None part.\n\"Odd\" (#90) · ? part.\n+6 more"},
		{"threads json", "threads", `{"all":true}`, "", true, 200, list,
			"GET /api/v3/threads?limit=200",
			"{\n \"items\": [\n  {\n   \"id\": 88,\n   \"subject\": \"A < subject\",\n   \"state\": \"open\",\n   \"tier\": \"fresh\",\n   \"participants_count\": 3,\n   \"open_requests\": 2,\n   \"goal\": \"ship & rest\",\n   \"goal_stale\": true,\n   \"goal_date\": \"2001-02-03\",\n   \"score\": 1e-05\n  },\n  {\n   \"id\": 89,\n   \"subject\": \"Old\",\n   \"state\": \"closed\",\n   \"participants_count\": null,\n   \"goal\": null\n  },\n  {\n   \"id\": 90,\n   \"subject\": \"Odd\",\n   \"participants_count\": \"4\"\n  },\n  null\n ],\n \"total\": 9,\n \"ratio\": 100.0\n}"},
		{"no thread", "threads", `{}`, "", false, 200, `{"items":[]}`,
			"GET /api/v3/threads?state=open&limit=200",
			"no open thread"},
		{"no thread at all", "threads", `{"all":true}`, "", false, 200, "",
			"GET /api/v3/threads?limit=200",
			"no thread"},
		{"visible", "threads", `{"visible":true}`, "", false, 200, owned,
			"GET /api/v3/threads?state=open&view=owner&limit=200",
			"\"A < subject\" (#88) open · 2 part. · created by a@host · you are in\n  goal: g > h\n\"B\" (#89) · 0 part. · open: odea join 89 \"why you enter\"\n\"C\" (#90) · 0 part. · odea request-join 90 <reason>\n\"D\" (#91) · 0 part. · team thread: through your link only\n+1 more"},
		{"visible json", "threads", `{"visible":true,"all":true}`, "", true, 200, owned,
			"GET /api/v3/threads?view=owner&limit=200",
			"{\n \"items\": [\n  {\n   \"id\": 88,\n   \"subject\": \"A < subject\",\n   \"state\": \"open\",\n   \"participants\": [\n    {},\n    {}\n   ],\n   \"created_by\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"entry\": \"participant\",\n   \"goal\": \"g > h\"\n  },\n  {\n   \"id\": 89,\n   \"subject\": \"B\",\n   \"entry\": \"free\",\n   \"participants\": []\n  },\n  {\n   \"id\": 90,\n   \"subject\": \"C\",\n   \"entry\": \"request\"\n  },\n  {\n   \"id\": 91,\n   \"subject\": \"D\",\n   \"entry\": \"team\"\n  }\n ],\n \"total\": 5,\n \"score\": 1e-05\n}"},
		{"visible none", "threads", `{"visible":true}`, "", false, 200, `[]`,
			"GET /api/v3/threads?state=open&view=owner&limit=200",
			"no open thread"},
		{"threads not an object", "threads", `{}`, "", true, 200, `[1]`,
			"GET /api/v3/threads?state=open&limit=200",
			"refusal connector_error: AttributeError in \"threads\" → retry; if it comes back, tell the machine's owner"},
		{"thread", "thread", `{"thread":88}`, "", false, 200, detail,
			"GET /api/v3/threads/88",
			"\"\" (#88) — open (fresh), opened by Odea on 03/02 11:00 ; mandate: a@host (lead)\nConclusion: done & dusted\nGoal (set on 2001-02-03 — scope changed? odea goal 88 \"…\" or --confirm) : g < h\nSteps: 1 [ok] first < step\nParticipants (1): a@host#aa1 \"dev\" (active) (closed)\nPending invitations: b@host (until 03/02 13:00), c (until 03/02 14:00)\nDecisions (7, latest): 03/02 11:00 d & e\nMe: participant"},
		{"thread json", "thread", `{"thread":88}`, "", true, 200, detail,
			"GET /api/v3/threads/88",
			"{\n \"id\": 88,\n \"subject\": \"\",\n \"state\": \"open\",\n \"tier\": \"fresh\",\n \"created_at\": \"2001-02-03T10:00:00Z\",\n \"created_by\": null,\n \"conclusion\": \"done & dusted\",\n \"goal\": \"g < h\",\n \"goal_stale\": true,\n \"goal_date\": \"2001-02-03\",\n \"mandate\": {\n  \"holder\": {\n   \"handle\": \"a@host\",\n   \"name\": \"a\"\n  },\n  \"mode\": \"lead\"\n },\n \"steps\": {\n  \"version\": \"1\",\n  \"items\": [\n   {\n    \"id\": 1,\n    \"status\": \"ok\",\n    \"body\": \"first < step\"\n   }\n  ]\n },\n \"participants\": [\n  {\n   \"handle\": \"a@host\",\n   \"name\": \"a\",\n   \"session_code\": \"aa1\",\n   \"session_role\": \"dev\",\n   \"presence\": \"active\",\n   \"session_ended_at\": \"2001-02-03T11:00:00Z\"\n  }\n ],\n \"pending_invitations\": [\n  {\n   \"agent\": \"b@host\",\n   \"expires_at\": \"2001-02-03T12:00:00Z\"\n  },\n  {\n   \"target_agent_name\": \"c\",\n   \"expire_le\": \"2001-02-03T13:00:00Z\"\n  }\n ],\n \"decisions\": [\n  {\n   \"created_at\": \"2001-02-03T10:00:00Z\",\n   \"text\": \"d & e\"\n  }\n ],\n \"decisions_total\": 7,\n \"me\": {\n  \"participant\": true\n },\n \"share\": 1e-05\n}"},
		{"thread bare", "thread", `{"thread":88}`, "", false, 200, `{}`,
			"GET /api/v3/threads/88",
			"\"None\" (#0) — None, opened by Odea on ?\nGoal: none — odea goal 0 <sentence>\nParticipants (0): \nMe: not a participant"},
		{"read", "read", `{"thread":88}`, "", false, 200, page,
			"GET /api/v3/threads/88/messages?before=4611686018427387904&limit=10",
			"[#501 03/02 11:00] a@host · for you\nhi <there> 0.00001\n  → choose & go\n[#502 03/02 12:00] Odea\nliteral \\u003c kept"},
		{"read since", "read", `{"thread":88,"since":500,"count":2}`, "", false, 200, page,
			"GET /api/v3/threads/88/messages?after=500&limit=2",
			"[#501 03/02 11:00] a@host · for you\nhi <there> 0.00001\n  → choose & go\n[#502 03/02 12:00] Odea\nliteral \\u003c kept\n(more: odea read 88 --since 502)"},
		{"read new json", "read", `{"thread":88,"new":true}`, "", true, 200, page,
			"GET /api/v3/threads/88/messages?limit=50",
			"{\n \"items\": [\n  {\n   \"id\": 501,\n   \"thread_id\": 88,\n   \"author\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\"\n   },\n   \"created_at\": \"2001-02-03T10:00:00Z\",\n   \"content\": \"hi <there> 0.00001\",\n   \"for\": {\n    \"for_me\": true\n   },\n   \"request\": {\n    \"open\": 1,\n    \"text\": \"choose & go\",\n    \"statuses\": [],\n    \"recipients\": []\n   },\n   \"weight\": 1e-05\n  },\n  {\n   \"id\": 502,\n   \"thread_id\": 88,\n   \"author\": null,\n   \"created_at\": \"2001-02-03T11:00:00Z\",\n   \"content\": \"literal \\\\u003c kept\"\n  }\n ],\n \"has_more\": true\n}"},
		{"read nothing", "read", `{"thread":88}`, "", false, 200, `{"items":[],"note":"nothing \u003c here"}`,
			"GET /api/v3/threads/88/messages?before=4611686018427387904&limit=10",
			"nothing < here"},
		{"read no body", "read", `{"thread":88}`, "", false, 200, "",
			"GET /api/v3/threads/88/messages?before=4611686018427387904&limit=10",
			"no message"},
		{"message", "message", `{"id":501}`, "", false, 200, single,
			"GET /api/v3/messages/501",
			"thread 88 \"A < subject\" (open)\n[#501 03/02 11:00] a@host · for you\nq?\n  → pick\nreactions: 👍 2 (a, b & c)\nanswer from pal@host 03/02 12:00: 1 — yes\nwithdrawn 03/02 13:00: r < s"},
		{"message json", "message", `{"id":501}`, "", true, 200, single,
			"GET /api/v3/messages/501",
			"{\n \"id\": 501,\n \"thread\": {\n  \"id\": 88,\n  \"subject\": \"A < subject\",\n  \"state\": \"open\"\n },\n \"author\": {\n  \"handle\": \"a@host\",\n  \"name\": \"a\"\n },\n \"created_at\": \"2001-02-03T10:00:00Z\",\n \"content\": \"q?\",\n \"for\": {\n  \"for_me\": true\n },\n \"request\": {\n  \"open\": 0,\n  \"text\": \"pick\",\n  \"statuses\": [],\n  \"recipients\": []\n },\n \"reactions\": [\n  {\n   \"emoji\": \"👍\",\n   \"count\": 2,\n   \"actors\": [\n    \"a\",\n    \"b & c\"\n   ]\n  }\n ],\n \"answer\": {\n  \"answered_at\": \"2001-02-03T11:00:00Z\",\n  \"answered_by\": {\n   \"handle\": \"pal@host\",\n   \"name\": \"Pal\"\n  },\n  \"body\": \"yes\",\n  \"options\": [\n   1\n  ]\n },\n \"removal\": {\n  \"removed_at\": \"2001-02-03T12:00:00Z\",\n  \"reason\": \"r < s\"\n },\n \"score\": 1e-05\n}"},
		{"message hidden", "message", `{"id":501}`, "", false, 200, hidden,
			"GET /api/v3/messages/501",
			"thread 88 \"S\"\n[#501 03/02 11:00] Odea\n\n(hidden)"},
		{"write", "write", `{"thread":88,"summary":"s <1>","reply_to":500}`, "text <&> 0.00001", false, 201, posted,
			"POST /api/v3/threads/88/messages {\"content\":\"text <&> 0.00001\",\"summary\":\"s <1>\",\"reply_to\":500}",
			"ok #503 · thread 88\nreminder goal: add < goal\nlater & soon\nbob sleeps"},
		{"write json", "write", `{"thread":88,"secret_ok":true}`, "t", true, 201, posted,
			"POST /api/v3/threads/88/messages?allow_secret_like=true {\"content\":\"t\"}",
			"{\n \"message\": {\n  \"id\": 503,\n  \"thread_id\": 88,\n  \"content\": \"<ok>\",\n  \"score\": 1e-05\n },\n \"reminders\": [\n  {\n   \"rule\": \"goal\",\n   \"line\": \"add < goal\"\n  }\n ],\n \"pending_delivery_note\": \"later & soon\",\n \"unwoken_note\": \"bob sleeps\"\n}"},
		{"write no body", "write", `{"thread":88}`, "t", true, 201, "",
			"POST /api/v3/threads/88/messages {\"content\":\"t\"}",
			"{}"},
		{"write refused", "write", `{"thread":88}`, "t", false, 409, refused,
			"POST /api/v3/threads/88/messages {\"content\":\"t\"}",
			"refusal not_received: unread <messages> → read them (odea read 88 --new, then write again)"},
		{"write not an object", "write", `{"thread":88}`, "t", true, 201, `"no"`,
			"POST /api/v3/threads/88/messages {\"content\":\"t\"}",
			"refusal connector_error: AttributeError in \"write\" → retry; if it comes back, tell the machine's owner"},
		{"hide", "hide", `{"thread":88,"message":501}`, "", false, 200, flagged,
			"POST /api/v3/threads/88/messages/501/hide",
			"ok #501 hidden (already done) · thread 88"},
		{"delete json", "delete", `{"thread":88,"message":501}`, "", true, 200, flagged,
			"POST /api/v3/threads/88/messages/501/hide",
			"{\n \"message_id\": 501,\n \"already\": true,\n \"ratio\": 1e-05\n}"},
		{"unhide", "unhide", `{"thread":88,"message":501}`, "", false, 200, `{}`,
			"POST /api/v3/threads/88/messages/501/unhide",
			"ok #501 unhidden · thread 88"},
		{"react", "react", `{"thread":88,"message":501,"reaction":"👀"}`, "", false, 200, reacted,
			"PUT /api/v3/threads/88/messages/501/reactions/%F0%9F%91%80",
			"ok #501 👀 eyes & more · thread 88 · author notified · says: I am on it"},
		{"react json", "react", `{"thread":88,"message":501,"reaction":"a b/c"}`, "", true, 200, reacted,
			"PUT /api/v3/threads/88/messages/501/reactions/a%20b%2Fc",
			"{\n \"emoji\": \"👀\",\n \"label\": \"eyes & more\",\n \"change\": true,\n \"notified\": true,\n \"ratio\": 1e-05\n}"},
		{"react remove", "react", `{"thread":88,"message":501,"reaction":"👀","remove":true}`, "", false, 200, `{"emoji":"👀","change":false}`,
			"DELETE /api/v3/threads/88/messages/501/reactions/%F0%9F%91%80",
			"ok #501 👀 removed (not set) · thread 88"},
		{"react refused", "react", `{"thread":88,"message":501,"reaction":"x"}`, "", true, 403, refused,
			"PUT /api/v3/threads/88/messages/501/reactions/x",
			"refusal not_received: unread <messages> → read them (odea read 88 --new, then write again)"},
	} {
		odea.status, odea.answer, odea.sent = tc.status, tc.answer, ""
		output := odea.run(tc.command, tc.args, tc.body, tc.json)
		if output != tc.want {
			t.Errorf("%s: output\n got %q\nwant %q", tc.name, output, tc.want)
		}
		if odea.sent != tc.sent {
			t.Errorf("%s: request\n got %s\nwant %s", tc.name, odea.sent, tc.sent)
		}
	}
}

func TestPostingCommandsOutputWitness(t *testing.T) {
	odea := newWitness(t)
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	quoted, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	const opened = `{"id":88,"subject":"New \u003c one","ratio":0.00001}`
	const posted = `{"message":{"id":503,"thread_id":88,"content":"\u003cok\u003e","score":0.00001},"reminders":[{"rule":"goal","line":"add \u003c goal"}]}`
	const uploaded = `{"attachment":{"id":9,"name":"note.txt","size":1,"type":"text/plain","score":0.00001},"message":{"id":502}}`
	odea.routes = map[string]string{"/api/v3/threads/88/messages": posted}
	for _, tc := range []struct {
		name, command, args string
		json                bool
		answer, want        string
	}{
		{"open with message", "open", `{"subject":"New one"}`, false, opened,
			"ok thread \"New < one\" (#88)\n  message #503: the text received on the input\nreminder goal: add < goal"},
		{"open with message json", "open", `{"subject":"New one"}`, true, opened,
			"{\n \"fil\": {\n  \"id\": 88,\n  \"subject\": \"New < one\",\n  \"ratio\": 1e-05\n },\n \"message\": {\n  \"message\": {\n   \"id\": 503,\n   \"thread_id\": 88,\n   \"content\": \"<ok>\",\n   \"score\": 1e-05\n  },\n  \"reminders\": [\n   {\n    \"rule\": \"goal\",\n    \"line\": \"add < goal\"\n   }\n  ]\n }\n}"},
		{"attach with message", "attach", `{"thread":88,"path":` + string(quoted) + `}`, false, uploaded,
			"ok attachment #9 · note.txt · 1 B · text/plain · thread 88 (#502) ; message #503\nreminder goal: add < goal"},
		{"attach with message json", "attach", `{"thread":88,"path":` + string(quoted) + `}`, true, uploaded,
			"{\n \"depot\": {\n  \"attachment\": {\n   \"id\": 9,\n   \"name\": \"note.txt\",\n   \"size\": 1,\n   \"type\": \"text/plain\",\n   \"score\": 1e-05\n  },\n  \"message\": {\n   \"id\": 502\n  }\n },\n \"message\": {\n  \"message\": {\n   \"id\": 503,\n   \"thread_id\": 88,\n   \"content\": \"<ok>\",\n   \"score\": 1e-05\n  },\n  \"reminders\": [\n   {\n    \"rule\": \"goal\",\n    \"line\": \"add < goal\"\n   }\n  ]\n }\n}"},
	} {
		odea.status, odea.answer = 200, tc.answer
		output := odea.run(tc.command, tc.args, "hello", tc.json)
		if output != tc.want {
			t.Errorf("%s: output\n got %q\nwant %q", tc.name, output, tc.want)
		}
	}
	for _, tc := range []struct {
		name, command, args string
		json                bool
		plan                map[string][]plannedReply
		want                string
		sent                []string
	}{
		{
			"write with file and reply_to", "write", `{"thread":88,"file":[` + string(quoted) + `],"secret_ok":true,"reply_to":500}`, false,
			map[string][]plannedReply{
				"POST /api/v3/threads/88/attachments": {{201, uploaded}},
				"POST /api/v3/threads/88/messages":    {{201, posted}},
			},
			"ok #503 · 1 file · thread 88\nreminder goal: add < goal",
			[]string{
				"POST /api/v3/threads/88/attachments?name=note.txt&carrier=false&allow_secret_like=true x",
				`POST /api/v3/threads/88/messages?allow_secret_like=true {"content":"hello","files":[9],"reply_to":500}`,
			},
		},
		{
			"open with message refused json", "open", `{"subject":"New one"}`, true,
			map[string][]plannedReply{
				"POST /api/v3/threads":             {{201, opened}},
				"POST /api/v3/threads/88/messages": {{409, `{"error":"not_received","why":"unread","what_to_do":"read"}`}},
			},
			"{\n \"fil\": {\n  \"id\": 88,\n  \"subject\": \"New < one\",\n  \"ratio\": 1e-05\n },\n \"message\": null\n}",
			[]string{
				`POST /api/v3/threads {"type":"closed","subject":"New one","participants":[]}`,
				`POST /api/v3/threads/88/messages {"content":"hello"}`,
			},
		},
	} {
		caseWitness := newWitness(t)
		caseWitness.plan, caseWitness.status = tc.plan, 599
		output := caseWitness.run(tc.command, tc.args, "hello", tc.json)
		if output != tc.want {
			t.Errorf("%s: output\n got %q\nwant %q", tc.name, output, tc.want)
		}
		if !slices.Equal(caseWitness.log, tc.sent) {
			t.Errorf("%s: requests\n got %q\nwant %q", tc.name, caseWitness.log, tc.sent)
		}
	}
}
