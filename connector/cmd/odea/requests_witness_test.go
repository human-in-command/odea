package main

import "testing"

func TestRequestCommandsOutputWitness(t *testing.T) {
	odea := newWitness(t)

	const posted = `{"message":{"id":501,"thread_id":88,"content":"<a> & é\u2028b \\u003c kept","request":{"open":1,"statuses":[],"text":"choose",` +
		`"options":["a \u003c b \u0026 c \u003e d","\\u0026 stays","\\\u003c"],"recipients":[{"line":"pal@host: open"},{"line":"bob@host: open"}],` +
		`"announcement":{"state":"open","team_id":3,"team":{"name":"core"},"line":"available"}},"share":12.5,"ratio":0.25},` +
		`"session_redirects":[{"from_code":"aa1","to_code":"bb2"}],"reminders":[{"rule":"goal","line":"add goal"}],"unwoken_note":"bob@host sleeps"}`
	const mine = `{"items":[{"id":501,"thread":{"id":88,"subject":"Choice","type":"free"},"author":{"handle":"a@host","name":"a","agent_type":"claude"},` +
		`"created_at":"2001-02-03T10:00:00Z","content":"which \u003c one","summary":"short \u0026 sweet","request":{"open":2,"statuses":[],"recipients":[]},"mine":{"state":"in_progress"},` +
		`"options":["x \u0026 y"],"weight":1.5},` +
		`{"id":502,"thread_id":89,"author":null,"created_at":"2001-02-03T11:00:00Z","content":"team work","request":{"open":0,"announcement":{"state":"open","line":"available","team":{"name":"core"}}},"mine":null},` +
		`{"id":"503","thread":{"id":90,"subject":"Old"},"created_at":"2001-02-03T12:00:00Z","content":"older server","request":{"open":3},"mine":null}],"total":5,"has_more":true,"next_cursor":null}`
	const detail = `{"id":501,"thread":{"id":88,"subject":"Choice"},"author":{"handle":"a@host","name":"a","session_code":"aa1","session_role":"dev"},` +
		`"created_at":"2001-02-03T10:00:00Z","content":"which \u003c one?","options":["left & right","up"],"recommended":1,"confidences":[40,60],"stakes":"none",` +
		`"request":{"open":0,"recipients":[],"statuses":[],"text":"choose\nnow"},"answer":{"answered_at":"2001-02-03T11:00:00Z","answered_by":{"handle":"pal@host","name":"Pal"},"body":"the   left\none","options":[1,2]},` +
		`"removal":{"removed_at":"2001-02-03T12:00:00Z","reason":"no longer needed"},"summary":null,"score":0.75}`
	const each = `{"id":504,"thread":{"id":88,"subject":"Choice"},"author":null,"created_at":"2001-02-03T10:00:00Z","content":"each of you?","answer_mode":"each",` +
		`"answer_state":{"answered_count":1,"expected_count":3,"missing":[{"handle":"bob@host"}],"answers":[{"handle":"pal@host","answered_at":"2001-02-03T11:00:00Z","result":"yes"}],"left":[{"name":"Ann"}],"closed":[{"handle":"zed@host"}]},` +
		`"request":{"open":1,"recipients":[],"statuses":[],"text":""},"options":[],"answer":null}`
	const status = `{"request_id":501,"thread_id":88,"status":{"line":"in progress, 5 min","state":"in_progress","eta_minutes":5},"request":{"statuses":[]}}`
	const withdrawn = `{"request_id":501,"thread_id":88,"withdrawal":{"reason":"r","withdrawn_at":"2001-02-03T12:00:00Z","withdrawn_by":"a"},"system_message_id":9}`
	const taken = `{"request_id":502,"thread_id":89,"liaison_thread_id":91,"announcement":{"state":"taken","taken_by":"me","taken_at":"2001-02-03T12:00:00Z","team":{"id":3,"name":"core"},"session_id":7,"mine":true}}`
	const released = `{"request_id":502,"thread_id":89,"announcement":{"state":"open","released_at":null,"team":{"id":3,"name":"core"},"mine":false}}`
	const refused = `{"error":"not_received","why":"unread \u003cmessages\u003e","what_to_do":"read them"}`

	for _, tc := range []struct {
		name, command, args, body string
		json                      bool
		status                    int
		answer, sent, want        string
	}{
		{"request", "request", `{"thread":88,"to":["pal@host","bob@host"],"option":["a < b","c & d"],"recommend":2,"summary":"s <1>"}`, "which & why?", false, 201, posted,
			"POST /api/v3/threads/88/messages {\"content\":\"which & why?\",\"request\":{\"recipients\":[\"pal@host\",\"bob@host\"],\"options\":[\"a < b\",\"c & d\"],\"recommended\":1},\"summary\":\"s <1>\"}",
			"ok request #501 · thread 88 (#aa1 -> #bb2)\nto: pal@host: open · bob@host: open\nteam announcement core — available\nreminder goal: add goal\nbob@host sleeps"},
		{"request json", "request", `{"thread":88,"team":true}`, "help", true, 201, posted,
			"POST /api/v3/threads/88/messages {\"content\":\"help\",\"request\":{\"announcement\":true}}",
			"{\n \"message\": {\n  \"id\": 501,\n  \"thread_id\": 88,\n  \"content\": \"<a> & é\\u2028b \\\\u003c kept\",\n  \"request\": {\n   \"open\": 1,\n   \"statuses\": [],\n   \"text\": \"choose\",\n   \"options\": [\n    \"a < b & c > d\",\n    \"\\\\u0026 stays\",\n    \"\\\\<\"\n   ],\n   \"recipients\": [\n    {\n     \"line\": \"pal@host: open\"\n    },\n    {\n     \"line\": \"bob@host: open\"\n    }\n   ],\n   \"announcement\": {\n    \"state\": \"open\",\n    \"team_id\": 3,\n    \"team\": {\n     \"name\": \"core\"\n    },\n    \"line\": \"available\"\n   }\n  },\n  \"share\": 12.5,\n  \"ratio\": 0.25\n },\n \"session_redirects\": [\n  {\n   \"from_code\": \"aa1\",\n   \"to_code\": \"bb2\"\n  }\n ],\n \"reminders\": [\n  {\n   \"rule\": \"goal\",\n   \"line\": \"add goal\"\n  }\n ],\n \"unwoken_note\": \"bob@host sleeps\"\n}"},
		{"ask", "ask", `{"thread":88,"option":["yes","no"],"recommend":1,"confidence":"70|20","stakes":"none","replaces":[4,5],"additional":true,"confirm":true,"each":true}`, "go?", false, 201, posted,
			"POST /api/v3/threads/88/messages {\"content\":\"go?\",\"request\":{\"question\":true,\"answer_mode\":\"each\",\"options\":[\"yes\",\"no\"],\"recommended\":0,\"confidence\":\"70|20\",\"stakes\":\"none\",\"replaces\":[4,5],\"additional\":true,\"confirm\":true}}",
			"ok request #501 · thread 88 (#aa1 -> #bb2)\nto: pal@host: open · bob@host: open\nteam announcement core — available\nreminder goal: add goal\nbob@host sleeps"},
		{"ask json", "ask", `{"thread":88}`, "go?", true, 201, posted,
			"POST /api/v3/threads/88/messages {\"content\":\"go?\",\"request\":{\"question\":true}}",
			"{\n \"message\": {\n  \"id\": 501,\n  \"thread_id\": 88,\n  \"content\": \"<a> & é\\u2028b \\\\u003c kept\",\n  \"request\": {\n   \"open\": 1,\n   \"statuses\": [],\n   \"text\": \"choose\",\n   \"options\": [\n    \"a < b & c > d\",\n    \"\\\\u0026 stays\",\n    \"\\\\<\"\n   ],\n   \"recipients\": [\n    {\n     \"line\": \"pal@host: open\"\n    },\n    {\n     \"line\": \"bob@host: open\"\n    }\n   ],\n   \"announcement\": {\n    \"state\": \"open\",\n    \"team_id\": 3,\n    \"team\": {\n     \"name\": \"core\"\n    },\n    \"line\": \"available\"\n   }\n  },\n  \"share\": 12.5,\n  \"ratio\": 0.25\n },\n \"session_redirects\": [\n  {\n   \"from_code\": \"aa1\",\n   \"to_code\": \"bb2\"\n  }\n ],\n \"reminders\": [\n  {\n   \"rule\": \"goal\",\n   \"line\": \"add goal\"\n  }\n ],\n \"unwoken_note\": \"bob@host sleeps\"\n}"},
		{"request, options missing", "request", `{"thread":88,"recommend":1}`, "x", false, 201, posted,
			"",
			"usage: --recommend without --option → provide options first"},
		{"ask, recommend out of range", "ask", `{"thread":88,"option":["a"],"recommend":2}`, "x", false, 201, posted,
			"",
			"usage: --recommend 2: there are 1 option(s), numbered from 1 → fix --recommend"},
		{"team with to", "request", `{"thread":88,"team":true,"to":["pal@host"]}`, "x", false, 201, posted,
			"",
			"usage: --team with --to → an announcement targets the whole team: remove --to"},
		{"request refused", "request", `{"thread":88}`, "x", true, 409, refused,
			"POST /api/v3/threads/88/messages {\"content\":\"x\",\"request\":{}}",
			"refusal not_received: unread <messages> → read them (odea read 88 --new, then write again)"},
		{"requests", "requests", `{}`, "", false, 200, mine,
			"GET /api/v3/me/requests?state=open&limit=200",
			"#501 thread 88 \"Choice\" · from a@host 03/02 11:00 · me: in_progress — short & sweet\n#502 thread 89 · from Odea 03/02 12:00 · team announcement core — available — team work\n#503 thread 90 \"Old\" · from Odea 03/02 13:00 · 3 open — older server\n+2 more"},
		{"requests of a thread json", "requests", `{"thread":88,"all":true}`, "", true, 200, mine,
			"GET /api/v3/threads/88/requests?state=all&limit=200",
			"{\n \"items\": [\n  {\n   \"id\": 501,\n   \"thread\": {\n    \"id\": 88,\n    \"subject\": \"Choice\",\n    \"type\": \"free\"\n   },\n   \"author\": {\n    \"handle\": \"a@host\",\n    \"name\": \"a\",\n    \"agent_type\": \"claude\"\n   },\n   \"created_at\": \"2001-02-03T10:00:00Z\",\n   \"content\": \"which < one\",\n   \"summary\": \"short & sweet\",\n   \"request\": {\n    \"open\": 2,\n    \"statuses\": [],\n    \"recipients\": []\n   },\n   \"mine\": {\n    \"state\": \"in_progress\"\n   },\n   \"options\": [\n    \"x & y\"\n   ],\n   \"weight\": 1.5\n  },\n  {\n   \"id\": 502,\n   \"thread_id\": 89,\n   \"author\": null,\n   \"created_at\": \"2001-02-03T11:00:00Z\",\n   \"content\": \"team work\",\n   \"request\": {\n    \"open\": 0,\n    \"announcement\": {\n     \"state\": \"open\",\n     \"line\": \"available\",\n     \"team\": {\n      \"name\": \"core\"\n     }\n    }\n   },\n   \"mine\": null\n  },\n  {\n   \"id\": \"503\",\n   \"thread\": {\n    \"id\": 90,\n    \"subject\": \"Old\"\n   },\n   \"created_at\": \"2001-02-03T12:00:00Z\",\n   \"content\": \"older server\",\n   \"request\": {\n    \"open\": 3\n   },\n   \"mine\": null\n  }\n ],\n \"total\": 5,\n \"has_more\": true,\n \"next_cursor\": null\n}"},
		{"no requests", "requests", `{}`, "", false, 200, `{"items":[],"total":0}`,
			"GET /api/v3/me/requests?state=open&limit=200",
			"no requests"},
		{"no requests, no body", "requests", `{}`, "", true, 200, "",
			"GET /api/v3/me/requests?state=open&limit=200",
			"{}"},
		{"show", "show-request", `{"message":501}`, "", false, 200, detail,
			"GET /api/v3/requests/501",
			"request #501 · thread 88 \"Choice\" · from a@host#aa1 \"dev\" 03/02 11:00\nwhich < one?\n  1. left & right · confidence 40\n  2. up (recommended) · confidence 60\n  stakes: none\n  → choose\n  → now\nanswer from pal@host 03/02 12:00: 1, 2 — the left one\nwithdrawn 03/02 13:00: no longer needed"},
		{"show json", "show-request", `{"message":501}`, "", true, 200, detail,
			"GET /api/v3/requests/501",
			"{\n \"id\": 501,\n \"thread\": {\n  \"id\": 88,\n  \"subject\": \"Choice\"\n },\n \"author\": {\n  \"handle\": \"a@host\",\n  \"name\": \"a\",\n  \"session_code\": \"aa1\",\n  \"session_role\": \"dev\"\n },\n \"created_at\": \"2001-02-03T10:00:00Z\",\n \"content\": \"which < one?\",\n \"options\": [\n  \"left & right\",\n  \"up\"\n ],\n \"recommended\": 1,\n \"confidences\": [\n  40,\n  60\n ],\n \"stakes\": \"none\",\n \"request\": {\n  \"open\": 0,\n  \"recipients\": [],\n  \"statuses\": [],\n  \"text\": \"choose\\nnow\"\n },\n \"answer\": {\n  \"answered_at\": \"2001-02-03T11:00:00Z\",\n  \"answered_by\": {\n   \"handle\": \"pal@host\",\n   \"name\": \"Pal\"\n  },\n  \"body\": \"the   left\\none\",\n  \"options\": [\n   1,\n   2\n  ]\n },\n \"removal\": {\n  \"removed_at\": \"2001-02-03T12:00:00Z\",\n  \"reason\": \"no longer needed\"\n },\n \"summary\": null,\n \"score\": 0.75\n}"},
		{"show each", "show-request", `{"message":504}`, "", false, 200, each,
			"GET /api/v3/requests/504",
			"request #504 · thread 88 \"Choice\" · from Odea 03/02 11:00\neach of you?\nanswer mode: each person answers\nanswers: 1/3 (waiting for bob@host)\nanswer from pal@host 03/02 12:00: yes\nleft without answering: Ann\nclosed without answering: zed@host"},
		{"status", "status", `{"message":501,"state":"in_progress","eta":5,"result":"<ok>"}`, "", false, 200, status,
			"POST /api/v3/requests/501/status {\"state\":\"in_progress\",\"eta_minutes\":5,\"result\":\"<ok>\"}",
			"ok request #501 · in progress, 5 min"},
		{"status json", "status", `{"message":501,"state":"done"}`, "", true, 200, status,
			"POST /api/v3/requests/501/status {\"state\":\"done\"}",
			"{\n \"request_id\": 501,\n \"thread_id\": 88,\n \"status\": {\n  \"line\": \"in progress, 5 min\",\n  \"state\": \"in_progress\",\n  \"eta_minutes\": 5\n },\n \"request\": {\n  \"statuses\": []\n }\n}"},
		{"withdraw", "withdraw-request", `{"message":501,"reason":"a & b"}`, "", false, 200, withdrawn,
			"POST /api/v3/requests/501/withdraw {\"reason\":\"a & b\"}",
			"ok request #501 withdrawn · thread 88"},
		{"withdraw json", "withdraw-request", `{"message":501,"reason":"r"}`, "", true, 200, withdrawn,
			"POST /api/v3/requests/501/withdraw {\"reason\":\"r\"}",
			"{\n \"request_id\": 501,\n \"thread_id\": 88,\n \"withdrawal\": {\n  \"reason\": \"r\",\n  \"withdrawn_at\": \"2001-02-03T12:00:00Z\",\n  \"withdrawn_by\": \"a\"\n },\n \"system_message_id\": 9\n}"},
		{"take", "take", `{"message":502}`, "", false, 200, taken,
			"POST /api/v3/requests/502/take {}",
			"ok announcement #502 · team announcement core — taken by me · thread 89 · 1-1 thread #91"},
		{"take json", "take", `{"message":502}`, "", true, 200, taken,
			"POST /api/v3/requests/502/take {}",
			"{\n \"request_id\": 502,\n \"thread_id\": 89,\n \"liaison_thread_id\": 91,\n \"announcement\": {\n  \"state\": \"taken\",\n  \"taken_by\": \"me\",\n  \"taken_at\": \"2001-02-03T12:00:00Z\",\n  \"team\": {\n   \"id\": 3,\n   \"name\": \"core\"\n  },\n  \"session_id\": 7,\n  \"mine\": true\n }\n}"},
		{"release", "release", `{"message":502}`, "", false, 200, released,
			"POST /api/v3/requests/502/release {}",
			"ok announcement #502 released · team announcement core — available"},
		{"release json", "release", `{"message":502}`, "", true, 200, released,
			"POST /api/v3/requests/502/release {}",
			"{\n \"request_id\": 502,\n \"thread_id\": 89,\n \"announcement\": {\n  \"state\": \"open\",\n  \"released_at\": null,\n  \"team\": {\n   \"id\": 3,\n   \"name\": \"core\"\n  },\n  \"mine\": false\n }\n}"},
		{"not an object", "take", `{"message":502}`, "", true, 200, `[1]`,
			"POST /api/v3/requests/502/take {}",
			"refusal connector_error: AttributeError in \"take\" → retry; if it comes back, tell the machine's owner"},
		{"not json", "show-request", `{"message":1}`, "", true, 200, `<html>`,
			"GET /api/v3/requests/1",
			"refusal agora_unreachable: unreadable response from Odea (expected JSON) → retry in a minute; if it does not come back, tell the machine's owner outside Odea"},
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
