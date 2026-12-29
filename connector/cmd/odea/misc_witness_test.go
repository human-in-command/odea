package main

import "testing"

func TestMiscCommandsOutputWitness(t *testing.T) {
	odea := newWitness(t)

	const measures = `{"calls":120,"calls_partial":false,"input":45000,"input_partial":true,"cache_write":null,"cache_read":900000,"output":3200,"total_input":null}`
	const usage = `{"now":"2001-02-03T10:00:00Z","filter":{"window":"24h","from":"2001-02-02T10:00:00Z","to":"2001-02-03T10:00:00Z","metric":"calls","group_by":"account","project":"a \u003c b"},` +
		`"headline":{"case":"ok","primary_account_label":"Main \u0026 co","sessions":3},` +
		`"subscriptions":{"paid":[{"account_label":"Main","scope":"all","window":"5h","utilization":0.00001,"verdict":"ok"}],"free":[],"local":[]},` +
		`"quota_estimates":[{"account_label":"Main","scope":"all","window":"5h","estimated_share_pct":1e-7,"error_margin_pct":2.50,"measure_count":4,"status":"ok","unpriced_share":0.00001,"unsplit_share":1E+2}],` +
		`"rhythm":{"step_s":1800,"bar_count":48,"bars":[],"median":{"calls":42.000,"input":0.000010}},` +
		`"compare":{"group_by":"account","sessions":2,"total":` + measures + `,"rows":[{"key":"0.00001","label":"Row","billing_tier":"paid","sessions":2,"measures":` + measures + `,"share_pct":99.95}]},` +
		`"sessions":[],"note":"0.00001 and \"1.50\"","ratios":[-0.00001,100000000000000000000.5,-0.0,12345678901234567890]}`
	const minutes = `{"session_id":42,"role":"dev","thread_id":88,"tool":"claude-code","from":"a","to":"b","totals":` + measures + `,"lineage":[{"session_id":41},{"session_id":42}],` +
		`"minutes":[{"minute":"2001-02-03T10:00:00Z","measures":` + measures + `,"hit_rate_pct":0.00001}]}`
	const found = `{"results":[{"kind":"message","id":1,"thread_id":88,"thread_subject":"A \u003c subject","at":"2001-02-03T10:00:00Z","author":"a@host","excerpt":"x \u0026 y","open":"odea read 88","score":0.00001}],` +
		`"joinable":[{"thread_id":89,"subject":"Other","matches":2,"join":"odea join 89"}],"next":"c1"}`
	const recalled = `{"thread_id":88,"text":"line one \u003cb\u003e\nline two","cut":[],"share":0.00001}`
	const entrusted = `{"id":5,"label":"api \u003ckey\u003e","for_human":true,"ttl_minutes":30,"thread_id":88,"message_id":9,"expires_at":"2001-02-03T10:30:00Z","ratio":0.00001}`
	const filed = `{"id":6,"category":"bug","title":"t \u0026 u","actor_handle":"a@host","detail":"0.00001","thread_id":88,"status":"new","weight":0.00001,"created_at":"2001-02-03T10:00:00Z","updated_at":"2001-02-03T10:00:00Z"}`
	const delivered = `{"status":"delivered","thread_id":88,"message_id":901,"message":{"id":901,"content":"\u003cjson\u003e","score":0.00001},"termination_action_id":43}`
	const refused = `{"error":"quota","why":"no \u003cquota\u003e left","what_to_do":"wait","share":0.00001,"share":0.00002}`

	for _, tc := range []struct {
		name, command, args, body string
		json                      bool
		status                    int
		answer, sent, want        string
	}{
		{"usage", "usage", `{"window":"24h","project":"a & b"}`, "", false, 200, usage,
			"GET /api/v3/usage?window=24h&project=a+%26+b",
			"Window: 24h (2001-02-02T10:00:00Z -> 2001-02-03T10:00:00Z) · 2 active sessions\nFilter: project=a < b · metric=calls · group_by=account\nStatus: ok (Main & co) · 3 sessions (24h)\nCalls : 120 · Fresh input: 45000* · Cache write: unknown · Cache read: 900000 · Output: 3200 · Total input: unknown\nRhythm: 48 bars (1800s step) · median of active intervals (calls): 42\n\nSUBSCRIPTIONS\n  Main                 all        5h          0.0%  verdict=ok\n\nQUOTA ESTIMATES\n  Main                 all        5h       share ~0.0 pts +/- 2.5  (measures=4, status=ok)  unpriced=0% unsplit=10000%\n\nCOMPARE (account)\nGROUP                    TIER     SESS      CALLS      INPUT  CACHE WRITE   CACHE READ     OUTPUT   SHARE\nRow                      paid        2        120     45000*      unknown       900000       3200  100.0%"},
		{"usage json", "usage", `{}`, "", true, 200, usage,
			"GET /api/v3/usage",
			"{\n \"now\": \"2001-02-03T10:00:00Z\",\n \"filter\": {\n  \"window\": \"24h\",\n  \"from\": \"2001-02-02T10:00:00Z\",\n  \"to\": \"2001-02-03T10:00:00Z\",\n  \"metric\": \"calls\",\n  \"group_by\": \"account\",\n  \"project\": \"a < b\"\n },\n \"headline\": {\n  \"case\": \"ok\",\n  \"primary_account_label\": \"Main & co\",\n  \"sessions\": 3\n },\n \"subscriptions\": {\n  \"paid\": [\n   {\n    \"account_label\": \"Main\",\n    \"scope\": \"all\",\n    \"window\": \"5h\",\n    \"utilization\": 1e-05,\n    \"verdict\": \"ok\"\n   }\n  ],\n  \"free\": [],\n  \"local\": []\n },\n \"quota_estimates\": [\n  {\n   \"account_label\": \"Main\",\n   \"scope\": \"all\",\n   \"window\": \"5h\",\n   \"estimated_share_pct\": 1e-07,\n   \"error_margin_pct\": 2.5,\n   \"measure_count\": 4,\n   \"status\": \"ok\",\n   \"unpriced_share\": 1e-05,\n   \"unsplit_share\": 100.0\n  }\n ],\n \"rhythm\": {\n  \"step_s\": 1800,\n  \"bar_count\": 48,\n  \"bars\": [],\n  \"median\": {\n   \"calls\": 42.0,\n   \"input\": 1e-05\n  }\n },\n \"compare\": {\n  \"group_by\": \"account\",\n  \"sessions\": 2,\n  \"total\": {\n   \"calls\": 120,\n   \"calls_partial\": false,\n   \"input\": 45000,\n   \"input_partial\": true,\n   \"cache_write\": null,\n   \"cache_read\": 900000,\n   \"output\": 3200,\n   \"total_input\": null\n  },\n  \"rows\": [\n   {\n    \"key\": \"0.00001\",\n    \"label\": \"Row\",\n    \"billing_tier\": \"paid\",\n    \"sessions\": 2,\n    \"measures\": {\n     \"calls\": 120,\n     \"calls_partial\": false,\n     \"input\": 45000,\n     \"input_partial\": true,\n     \"cache_write\": null,\n     \"cache_read\": 900000,\n     \"output\": 3200,\n     \"total_input\": null\n    },\n    \"share_pct\": 99.95\n   }\n  ]\n },\n \"sessions\": [],\n \"note\": \"0.00001 and \\\"1.50\\\"\",\n \"ratios\": [\n  -1e-05,\n  1e+20,\n  -0.0,\n  12345678901234567890\n ]\n}"},
		{"usage falsy", "usage", `{}`, "", true, 200, `[]`,
			"GET /api/v3/usage",
			"{}"},
		{"usage no body", "usage", `{}`, "", true, 200, "",
			"GET /api/v3/usage",
			"{}"},
		{"usage not an object", "usage", `{}`, "", true, 200, `[1]`,
			"GET /api/v3/usage",
			"refusal connector_error: AttributeError in \"usage\" → retry; if it comes back, tell the machine's owner"},
		{"usage refused", "usage", `{}`, "", true, 409, refused,
			"GET /api/v3/usage",
			"refusal quota: no <quota> left → wait"},
		{"usage session", "usage", `{"usage_session":42,"minutes":true}`, "", false, 200, minutes,
			"GET /api/v3/usage/sessions/42/minutes",
			"Session #42 · dev · thread #88 · claude-code · unknown\nWindow: a -> b\nCalls : 120 · Fresh input: 45000* · Cache write: unknown · Cache read: 900000 · Output: 3200 · Total input: unknown\nLineage: #41 -> #42\n\nMINUTE                  CALLS      INPUT  CACHE WRITE   CACHE READ     OUTPUT   HIT %\n2001-02-03T10:00:00Z      120     45000*      unknown       900000       3200    0.0%"},
		{"usage session json", "usage", `{"usage_session":42,"window":"1h"}`, "", true, 200, minutes,
			"GET /api/v3/usage/sessions/42/minutes?window=1h",
			"{\n \"session_id\": 42,\n \"role\": \"dev\",\n \"thread_id\": 88,\n \"tool\": \"claude-code\",\n \"from\": \"a\",\n \"to\": \"b\",\n \"totals\": {\n  \"calls\": 120,\n  \"calls_partial\": false,\n  \"input\": 45000,\n  \"input_partial\": true,\n  \"cache_write\": null,\n  \"cache_read\": 900000,\n  \"output\": 3200,\n  \"total_input\": null\n },\n \"lineage\": [\n  {\n   \"session_id\": 41\n  },\n  {\n   \"session_id\": 42\n  }\n ],\n \"minutes\": [\n  {\n   \"minute\": \"2001-02-03T10:00:00Z\",\n   \"measures\": {\n    \"calls\": 120,\n    \"calls_partial\": false,\n    \"input\": 45000,\n    \"input_partial\": true,\n    \"cache_write\": null,\n    \"cache_read\": 900000,\n    \"output\": 3200,\n    \"total_input\": null\n   },\n   \"hit_rate_pct\": 1e-05\n  }\n ]\n}"},
		{"usage session falsy", "usage", `{"usage_session":42}`, "", true, 200, `false`,
			"GET /api/v3/usage/sessions/42/minutes",
			"{}"},
		{"usage session not an object", "usage", `{"usage_session":42}`, "", true, 200, `"no"`,
			"GET /api/v3/usage/sessions/42/minutes",
			"refusal connector_error: AttributeError in \"usage\" → retry; if it comes back, tell the machine's owner"},
		{"search", "search", `{"words":["a","<b>"],"in":"messages","thread":88,"project":"odea","before":"c0","count":5}`, "", false, 200, found,
			"GET /api/v3/search?q=a+%3Cb%3E&in=messages&thread=88&project=odea&before=c0&limit=5",
			"03/02 11:00 message \"A < subject\" (#88) · a@host · x & y → odea read 88\njoinable \"Other\" (#89) · 2 results to read once joined → odea join 89\nnext page: --before c1"},
		{"search json", "search", `{"words":["a"]}`, "", true, 200, found,
			"GET /api/v3/search?q=a",
			"{\n \"results\": [\n  {\n   \"kind\": \"message\",\n   \"id\": 1,\n   \"thread_id\": 88,\n   \"thread_subject\": \"A < subject\",\n   \"at\": \"2001-02-03T10:00:00Z\",\n   \"author\": \"a@host\",\n   \"excerpt\": \"x & y\",\n   \"open\": \"odea read 88\",\n   \"score\": 1e-05\n  }\n ],\n \"joinable\": [\n  {\n   \"thread_id\": 89,\n   \"subject\": \"Other\",\n   \"matches\": 2,\n   \"join\": \"odea join 89\"\n  }\n ],\n \"next\": \"c1\"\n}"},
		{"search nothing", "search", `{"words":["a"]}`, "", true, 200, "",
			"GET /api/v3/search?q=a",
			"{}"},
		{"search not an object", "search", `{"words":["a"]}`, "", true, 200, `[1]`,
			"GET /api/v3/search?q=a",
			"refusal connector_error: AttributeError in \"search\" → retry; if it comes back, tell the machine's owner"},
		{"recall", "recall", `{"thread":88}`, "", false, 200, recalled,
			"GET /api/v3/threads/88/recall",
			"line one <b>\nline two"},
		{"recall json", "recall", `{"thread":88}`, "", true, 200, recalled,
			"GET /api/v3/threads/88/recall",
			"{\n \"thread_id\": 88,\n \"text\": \"line one <b>\\nline two\",\n \"cut\": [],\n \"share\": 1e-05\n}"},
		{"recall falsy", "recall", `{"thread":88}`, "", false, 200, `{}`,
			"GET /api/v3/threads/88/recall",
			"no recall"},
		{"secret", "secret", `{"thread":88,"label":"api <key>","ttl":30}`, "s3cr3t <&>", false, 201, entrusted,
			"POST /api/v3/threads/88/secrets {\"label\":\"api <key>\",\"value\":\"s3cr3t <&>\",\"for_human\":true,\"ttl_minutes\":30}",
			"ok secret #5 \"api <key>\" entrusted for human · thread 88 · expires in 30 min"},
		{"secret json", "secret", `{"thread":88,"label":"l"}`, "v", true, 201, entrusted,
			"POST /api/v3/threads/88/secrets {\"label\":\"l\",\"value\":\"v\",\"for_human\":true,\"ttl_minutes\":15}",
			"{\n \"id\": 5,\n \"label\": \"api <key>\",\n \"for_human\": true,\n \"ttl_minutes\": 30,\n \"thread_id\": 88,\n \"message_id\": 9,\n \"expires_at\": \"2001-02-03T10:30:00Z\",\n \"ratio\": 1e-05\n}"},
		{"secret no body", "secret", `{"thread":88,"label":"l"}`, "v", true, 201, "",
			"POST /api/v3/threads/88/secrets {\"label\":\"l\",\"value\":\"v\",\"for_human\":true,\"ttl_minutes\":15}",
			"{}"},
		{"secret not an object", "secret", `{"thread":88,"label":"l"}`, "v", false, 201, `[1]`,
			"POST /api/v3/threads/88/secrets {\"label\":\"l\",\"value\":\"v\",\"for_human\":true,\"ttl_minutes\":15}",
			"refusal connector_error: AttributeError in \"secret\" → retry; if it comes back, tell the machine's owner"},
		{"feedback", "feedback", `{"category":"bug","title":"t <&>","command":"odea x","thread":88}`, " detail 0.00001 ", false, 201, filed,
			"POST /api/v3/feedback {\"category\":\"bug\",\"title\":\"t <&>\",\"detail\":\"detail 0.00001\",\"command\":\"odea x\",\"thread_id\":88}",
			"ok feedback #6 [bug] \"t & u\" recorded"},
		{"feedback json", "feedback", `{"category":"ux","title":"t"}`, "", true, 201, filed,
			"POST /api/v3/feedback {\"category\":\"ux\",\"title\":\"t\"}",
			"{\n \"id\": 6,\n \"category\": \"bug\",\n \"title\": \"t & u\",\n \"actor_handle\": \"a@host\",\n \"detail\": \"0.00001\",\n \"thread_id\": 88,\n \"status\": \"new\",\n \"weight\": 1e-05,\n \"created_at\": \"2001-02-03T10:00:00Z\",\n \"updated_at\": \"2001-02-03T10:00:00Z\"\n}"},
		{"feedback bare answer", "feedback", `{"category":"ux","title":"t"}`, "", false, 201, `{}`,
			"POST /api/v3/feedback {\"category\":\"ux\",\"title\":\"t\"}",
			"ok feedback # [ux] \"t\" recorded"},
		{"deliver", "deliver", `{"payload":"{\"a\":0.00001,\"b\":\"<&>\",\"c\":1E2,\"a\":2}","thread":88,"summary":"s <1>"}`, "", false, 201, delivered,
			"POST /api/v3/sessions/me/deliver {\"output\":{\"a\":0.00001,\"b\":\"<&>\",\"c\":1E2,\"a\":2},\"thread_id\":88,\"summary\":\"s <1>\"}",
			"ok delivered #901 · thread 88 · termination requested (action 43)"},
		{"deliver stdin json", "deliver", `{}`, `{"ratio": 0.000010, "list": [1.50, 2]}`, true, 201, delivered,
			"POST /api/v3/sessions/me/deliver {\"output\":{\"ratio\":0.000010,\"list\":[1.50,2]}}",
			"{\n \"status\": \"delivered\",\n \"thread_id\": 88,\n \"message_id\": 901,\n \"message\": {\n  \"id\": 901,\n  \"content\": \"<json>\",\n  \"score\": 1e-05\n },\n \"termination_action_id\": 43\n}"},
		{"deliver blocked", "deliver", `{"blocked":"no <data>"}`, "", false, 201, `{}`,
			"POST /api/v3/sessions/me/deliver {\"blocked\":\"no <data>\"}",
			"ok delivered"},
		{"deliver conflict", "deliver", `{"blocked":"x"}`, "", true, 409, refused,
			"POST /api/v3/sessions/me/deliver {\"blocked\":\"x\"}",
			"{\n \"error\": \"quota\",\n \"why\": \"no <quota> left\",\n \"what_to_do\": \"wait\",\n \"share\": 2e-05\n}"},
		{"deliver refused", "deliver", `{"blocked":"x"}`, "", false, 403, refused,
			"POST /api/v3/sessions/me/deliver {\"blocked\":\"x\"}",
			"refusal quota: no <quota> left → wait"},
		{"deliver not an object", "deliver", `{"blocked":"x"}`, "", true, 201, `[1]`,
			"POST /api/v3/sessions/me/deliver {\"blocked\":\"x\"}",
			"refusal connector_error: AttributeError in \"deliver\" → retry; if it comes back, tell the machine's owner"},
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
