package main

import "testing"

func TestMachineCommandsOutputWitness(t *testing.T) {
	odea := newWitness(t)
	odea.routes = map[string]string{"/api/v3/onboarding/agora/versions": `{"format":1,"version":"9.9.9","published_at":"2001-02-03T10:00:00Z","key_id":"k","targets":{}}`}

	const overview = `{"vocabulary_version":1,"now":"2001-02-03T10:00:00Z","machines":[{"id":1,"machine":"alpha","mine":true,"kind":"workstation",` +
		`"system":{"os":"Linux","version":"6.1","arch":"x86_64","scale":0.00001},"connector":{"version":"1.2.3","alive":true},` +
		`"load":{"state":"fresh","minute":"2001-02-03T10:00:00Z","last":{"minute":"2001-02-03T10:00:00Z","cpu_percent":0.00001,"cpu_percent_max":99.5,"cpu_count":8,"memory_used_bytes":1073741824,"memory_total_bytes":4294967296},"mean_10m":{"cpu_percent":1e-7,"memory_used_bytes":1.5e21}},` +
		`"installations":[{"id":2,"tool":"claude-code","version":"2.0","state":"confirmed","capabilities":{"odea/host.session.spawn":{"state":"yes"}},` +
		`"declaration":{"models":[{"id":"model-a","default":true,"window":0.00002}],"note":"0.00001 and 1.50 stay \"0.00001\" \u003c"},"agora_model":"model-a","model_descriptions":{"model-a":{"rank":1,"summary":"small \u0026 fast"}}}],` +
		`"sessions":[{"id":1}],"roots":["/srv/a <b>"],"ratios":[-0.00001,0.000010,2.50,1E+2,100000000000000000000.5,-0.0,12345678901234567890]},` +
		`null,{"id":3,"machine":"beta","system":null,"connector":null,"installations":[],"sessions":[]}],"tool_accounts":[]}`
	const launched = `{"action":{"id":41,"type":"spawn","state":"requested","parameters":{"account_label":"main \u003cacc\u003e","model":"model-a","budget":0.00001,"note":"0.00001"},"thread_id":88,"brief_message_id":501,"tool":"claude-code","attached_docs":[{"id":1},{"id":2}]},` +
		`"action_id":41,"warning":"careful \u0026 slow","level_fallback":{"line":"level 2 instead of 3","score":0.00001}}`
	const flat = `{"id":42,"state":"pending","thread_id":90,"tool":"pi"}`
	const offers = `{"offers":[{"machine":"alpha","load":{"state":"fresh","minute":"2001-02-03T10:00:00Z","last":{"cpu_percent":0.00001,"cpu_count":8,"memory_used_bytes":0,"memory_total_bytes":1073741824},"mean_10m":{"cpu_percent":0.5}},"sessions_at_work":2,"tools":["claude-code"],"project":"approved","missing":[]},` +
		`{"machine":"beta","tools":[],"project":"not_approved","missing":[{"code":"offline"},{"code":"new_code","why":"a \u003c b"}]}],"own_machine_only":true}`
	const stopped = `{"action":{"id":43,"type":"terminate","state":"requested","parameters":{"grace":0.00001}},"action_id":43,"session_id":7,"mode":"graceful"}`
	const handed = `{"handoff":{"id":44,"session_id":7,"state":"requested","reason":"a \u003c b","share":0.00001},"id":44,"line":"write the note before 10:00 \u0026 stop"}`
	const refused = `{"error":"quota","why":"no \u003cquota\u003e left","what_to_do":"wait","share":0.00001}`

	for _, tc := range []struct {
		name, command, args, body string
		json                      bool
		status                    int
		answer, sent, want        string
	}{
		{"machines", "machines", `{}`, "", false, 200, overview,
			"GET /api/v3/machines",
			"alpha (Linux 6.1) · connector v1.2.3 alive · behind: no linux-amd64 binary in 9.9.9 · tools: claude-code 2.0 · 1 session(s)\n  load: cpu 0 % (max 100 %, 10 min 0 %) · 8 cpus · memory 1.0/4.0 GiB (10 min 1396983861923.2 GiB)\n  claude-code · model without --model: model-a (Odea default); tool default: model-a\n · no connector · tools: none · 0 session(s)\nbeta · no connector · tools: none · 0 session(s)"},
		{"machines models", "machines", `{"models":true}`, "", false, 200, overview,
			"GET /api/v3/machines",
			"alpha (Linux 6.1) · connector v1.2.3 alive · behind: no linux-amd64 binary in 9.9.9 · tools: claude-code 2.0 · 1 session(s)\n  load: cpu 0 % (max 100 %, 10 min 0 %) · 8 cpus · memory 1.0/4.0 GiB (10 min 1396983861923.2 GiB)\n  claude-code · model without --model: model-a (Odea default); tool default: model-a\n    - model-a [★ Odea default]\n · no connector · tools: none · 0 session(s)\nbeta · no connector · tools: none · 0 session(s)"},
		{"machines json", "machines", `{}`, "", true, 200, overview,
			"GET /api/v3/machines",
			"{\n \"vocabulary_version\": 1,\n \"now\": \"2001-02-03T10:00:00Z\",\n \"machines\": [\n  {\n   \"id\": 1,\n   \"machine\": \"alpha\",\n   \"mine\": true,\n   \"kind\": \"workstation\",\n   \"system\": {\n    \"os\": \"Linux\",\n    \"version\": \"6.1\",\n    \"arch\": \"x86_64\",\n    \"scale\": 1e-05\n   },\n   \"connector\": {\n    \"version\": \"1.2.3\",\n    \"alive\": true\n   },\n   \"load\": {\n    \"state\": \"fresh\",\n    \"minute\": \"2001-02-03T10:00:00Z\",\n    \"last\": {\n     \"minute\": \"2001-02-03T10:00:00Z\",\n     \"cpu_percent\": 1e-05,\n     \"cpu_percent_max\": 99.5,\n     \"cpu_count\": 8,\n     \"memory_used_bytes\": 1073741824,\n     \"memory_total_bytes\": 4294967296\n    },\n    \"mean_10m\": {\n     \"cpu_percent\": 1e-07,\n     \"memory_used_bytes\": 1.5e+21\n    }\n   },\n   \"installations\": [\n    {\n     \"id\": 2,\n     \"tool\": \"claude-code\",\n     \"version\": \"2.0\",\n     \"state\": \"confirmed\",\n     \"capabilities\": {\n      \"odea/host.session.spawn\": {\n       \"state\": \"yes\"\n      }\n     },\n     \"declaration\": {\n      \"models\": [\n       {\n        \"id\": \"model-a\",\n        \"default\": true,\n        \"window\": 2e-05\n       }\n      ],\n      \"note\": \"0.00001 and 1.50 stay \\\"0.00001\\\" <\"\n     },\n     \"agora_model\": \"model-a\",\n     \"model_descriptions\": {\n      \"model-a\": {\n       \"rank\": 1,\n       \"summary\": \"small & fast\"\n      }\n     }\n    }\n   ],\n   \"sessions\": [\n    {\n     \"id\": 1\n    }\n   ],\n   \"roots\": [\n    \"/srv/a <b>\"\n   ],\n   \"ratios\": [\n    -1e-05,\n    1e-05,\n    2.5,\n    100.0,\n    1e+20,\n    -0.0,\n    12345678901234567890\n   ]\n  },\n  null,\n  {\n   \"id\": 3,\n   \"machine\": \"beta\",\n   \"system\": null,\n   \"connector\": null,\n   \"installations\": [],\n   \"sessions\": []\n  }\n ],\n \"tool_accounts\": []\n}"},
		{"machines legacy", "machines", `{}`, "", false, 200, `{"items":[{"machine":"gamma","sessions":[1,null,2]}]}`,
			"GET /api/v3/machines",
			"gamma · no connector · tools: none · 2 session(s)"},
		{"no machines", "machines", `{}`, "", false, 200, `{"machines":[]}`,
			"GET /api/v3/machines",
			"no machines"},
		{"no machines, falsy", "machines", `{}`, "", true, 200, `[]`,
			"GET /api/v3/machines",
			"{}"},
		{"no machines, no body", "machines", `{}`, "", true, 200, "",
			"GET /api/v3/machines",
			"{}"},
		{"machines not an object", "machines", `{}`, "", true, 200, `[1]`,
			"GET /api/v3/machines",
			"refusal connector_error: AttributeError in \"machines\" → retry; if it comes back, tell the machine's owner"},
		{"spawn", "spawn", `{"thread":88,"machine":"alpha","role":"dev <1>","repo":"odea","tool":"auto","level":"standard","model":"model-a","effort":"high","isolation":"worktree","approved_by":12,"because":"a & b","confirm":true,"doc":[1,2],"readonly":true}`, "brief <&> 0.00001", false, 201, launched,
			"POST /api/v3/threads/88/sessions {\"machine\":\"alpha\",\"tool\":\"auto\",\"role\":\"dev <1>\",\"level\":\"standard\",\"repository\":\"odea\",\"model\":\"model-a\",\"reasoning\":\"high\",\"isolation\":\"worktree\",\"confirm\":true,\"approved_by\":12,\"because\":\"a & b\",\"doc_ids\":[1,2],\"doc_readonly\":true,\"brief\":\"brief <&> 0.00001\"}",
			"ok spawn requested (action 41, requested): claude-code on alpha (main <acc> · model-a), role \"dev <1>\"; the session will join thread 88; brief posted at msg 501\nlevel 2 instead of 3\ncareful & slow\nnext: once its lot is delivered, keep it idle while feedback or follow-up is possible; once the subject is closed, terminate it (odea terminate --action 41) and close the thread"},
		{"spawn json", "spawn", `{"thread":88,"machine":"alpha","role":"dev","folder":"/srv/a"}`, "", true, 201, launched,
			"POST /api/v3/threads/88/sessions {\"machine\":\"alpha\",\"role\":\"dev\",\"folder\":\"/srv/a\"}",
			"{\n \"action\": {\n  \"id\": 41,\n  \"type\": \"spawn\",\n  \"state\": \"requested\",\n  \"parameters\": {\n   \"account_label\": \"main <acc>\",\n   \"model\": \"model-a\",\n   \"budget\": 1e-05,\n   \"note\": \"0.00001\"\n  },\n  \"thread_id\": 88,\n  \"brief_message_id\": 501,\n  \"tool\": \"claude-code\",\n  \"attached_docs\": [\n   {\n    \"id\": 1\n   },\n   {\n    \"id\": 2\n   }\n  ]\n },\n \"action_id\": 41,\n \"warning\": \"careful & slow\",\n \"level_fallback\": {\n  \"line\": \"level 2 instead of 3\",\n  \"score\": 1e-05\n }\n}"},
		{"spawn new thread", "spawn", `{"new_thread":"Sub <ject>","goal":"g & h","machine":"alpha","role":"dev","repo":"odea","confirm_exhausted":true,"confirm_running":true}`, "go", false, 201, flat,
			"POST /api/v3/sessions/launch {\"machine\":\"alpha\",\"role\":\"dev\",\"repository\":\"odea\",\"confirm_exhausted\":true,\"confirm_running\":true,\"brief\":\"go\",\"new_thread\":{\"subject\":\"Sub <ject>\",\"goal\":\"g & h\"}}",
			"ok spawn requested (action 42, pending): pi on alpha, role \"dev\"; thread 90 opened, the session will join it\nnext: once its lot is delivered, keep it idle while feedback or follow-up is possible; once the subject is closed, terminate it (odea terminate --action 42) and close the thread"},
		{"spawn schema", "spawn", `{"thread":88,"machine":"alpha","role":"dev","repo":"odea","output_schema":"{\"type\":\"object\",\"properties\":{\"n\":{\"type\":\"number\",\"minimum\":0.00001}}}"}`, "", false, 201, flat,
			"POST /api/v3/sessions/spawn {\"machine\":\"alpha\",\"role\":\"dev\",\"repository\":\"odea\",\"output_schema\":{\"type\":\"object\",\"properties\":{\"n\":{\"type\":\"number\",\"minimum\":0.00001}}},\"thread_id\":88}",
			"ok spawn requested (action 42, pending): pi on alpha, role \"dev\"; the session will join thread 88\nnext: ephemeral task worker — once done, it will deliver structured JSON via odea deliver and terminate automatically"},
		{"spawn refused", "spawn", `{"thread":88,"machine":"alpha","role":"dev","repo":"odea"}`, "", true, 409, refused,
			"POST /api/v3/threads/88/sessions {\"machine\":\"alpha\",\"role\":\"dev\",\"repository\":\"odea\"}",
			"refusal quota: no <quota> left → wait"},
		{"spawn not an object", "spawn", `{"thread":88,"machine":"alpha","role":"dev","repo":"odea"}`, "", true, 201, `"no"`,
			"POST /api/v3/threads/88/sessions {\"machine\":\"alpha\",\"role\":\"dev\",\"repository\":\"odea\"}",
			"refusal connector_error: AttributeError in \"spawn\" → retry; if it comes back, tell the machine's owner"},
		{"offers", "spawn", `{"thread":88,"role":"dev","repo":"odea","tool":"AUTO","model":"m 1","level":"standard","effort":"high","isolation":"worktree","because":"a & b","approved_by":12}`, "brief", false, 200, offers,
			"GET /api/v3/sessions/spawn/offers?thread_id=88&project=odea&model=m+1&level=standard&effort=high&isolation=worktree&because=a+%26+b&approved_by=12",
			"nothing launched: no --machine given. What each machine offers to this launch:\nalpha — ready · cpu 0 % (10 min 0 %) · 8 cpus · 1.0 GiB free · 2 session(s) at work · tools: claude-code · project approved\nbeta — cannot take it: not connected; new_code (a < b) · load unknown · sessions at work unknown · tools: none · project not approved\nYour session launches on its own machine only.\nChoose one and run:\n  odea spawn 88 --machine <machine> --project odea --role dev --level standard --tool AUTO --effort high --isolation worktree --because 'a & b' --approved-by 12 --model 'm 1'\n(your brief was not kept: give it again)"},
		{"offers json", "spawn", `{"new_thread":"s","role":"dev","folder":"/srv/a","tool":"pi","approved_by":0}`, "", true, 200, offers,
			"GET /api/v3/sessions/spawn/offers?folder=%2Fsrv%2Fa&tool=pi",
			"{\n \"offers\": [\n  {\n   \"machine\": \"alpha\",\n   \"load\": {\n    \"state\": \"fresh\",\n    \"minute\": \"2001-02-03T10:00:00Z\",\n    \"last\": {\n     \"cpu_percent\": 1e-05,\n     \"cpu_count\": 8,\n     \"memory_used_bytes\": 0,\n     \"memory_total_bytes\": 1073741824\n    },\n    \"mean_10m\": {\n     \"cpu_percent\": 0.5\n    }\n   },\n   \"sessions_at_work\": 2,\n   \"tools\": [\n    \"claude-code\"\n   ],\n   \"project\": \"approved\",\n   \"missing\": []\n  },\n  {\n   \"machine\": \"beta\",\n   \"tools\": [],\n   \"project\": \"not_approved\",\n   \"missing\": [\n    {\n     \"code\": \"offline\"\n    },\n    {\n     \"code\": \"new_code\",\n     \"why\": \"a < b\"\n    }\n   ]\n  }\n ],\n \"own_machine_only\": true\n}"},
		{"offers not listed", "spawn", `{"thread":88,"role":"dev","repo":"odea"}`, "", false, 404, "not found",
			"GET /api/v3/sessions/spawn/offers?thread_id=88&project=odea",
			"usage: nothing launched: --machine is missing, and this server does not list what each machine offers → name one with --machine <machine> (the list: odea machines)"},
		{"terminate", "terminate", `{"session":"a role é"}`, "", false, 200, stopped,
			"POST /api/v3/sessions/a%20role%20%C3%A9/terminate",
			"ok termination of session a role é requested (action 43, requested)"},
		{"terminate json", "terminate", `{"session":"ab2cd"}`, "", true, 200, stopped,
			"POST /api/v3/sessions/ab2cd/terminate",
			"{\n \"action\": {\n  \"id\": 43,\n  \"type\": \"terminate\",\n  \"state\": \"requested\",\n  \"parameters\": {\n   \"grace\": 1e-05\n  }\n },\n \"action_id\": 43,\n \"session_id\": 7,\n \"mode\": \"graceful\"\n}"},
		{"terminate action", "terminate", `{"action":43}`, "", false, 200, `{"id":43,"state":"done"}`,
			"POST /api/v3/actions/43/terminate",
			"ok stop of spawn action 43 requested (action 43, done)"},
		{"terminate action json", "terminate", `{"action":43}`, "", true, 200, stopped,
			"POST /api/v3/actions/43/terminate",
			"{\n \"action\": {\n  \"id\": 43,\n  \"type\": \"terminate\",\n  \"state\": \"requested\",\n  \"parameters\": {\n   \"grace\": 1e-05\n  }\n },\n \"action_id\": 43,\n \"session_id\": 7,\n \"mode\": \"graceful\"\n}"},
		{"handoff", "handoff", `{"session":"ab2cd"}`, "", false, 200, handed,
			"POST /api/v3/sessions/ab2cd/handoffs",
			"ok handoff #44 · write the note before 10:00 & stop"},
		{"handoff full", "handoff", `{"session":"a role","reason":"r <&>","tool":"pi","model":"m","effort":"low","level":"max","confirm":true,"confirm_exhausted":true,"confirm_running":true,"approved_by":12}`, "", false, 200, handed,
			"POST /api/v3/sessions/a%20role/handoffs {\"reason\":\"r <&>\",\"tool\":\"pi\",\"model\":\"m\",\"reasoning\":\"low\",\"level\":\"max\",\"confirm\":true,\"confirm_exhausted\":true,\"approved_by\":12}",
			"ok handoff #44 · write the note before 10:00 & stop"},
		{"handoff json", "handoff", `{"session":"ab2cd","model":"model-a"}`, "", true, 200, handed,
			"POST /api/v3/sessions/ab2cd/handoffs {\"model\":\"model-a\"}",
			"{\n \"handoff\": {\n  \"id\": 44,\n  \"session_id\": 7,\n  \"state\": \"requested\",\n  \"reason\": \"a < b\",\n  \"share\": 1e-05\n },\n \"id\": 44,\n \"line\": \"write the note before 10:00 & stop\"\n}"},
		{"handoff refused", "handoff", `{"session":"ab2cd"}`, "", false, 409, refused,
			"POST /api/v3/sessions/ab2cd/handoffs",
			"refusal quota: no <quota> left → wait"},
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
