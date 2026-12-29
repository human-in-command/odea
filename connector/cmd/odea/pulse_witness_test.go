package main

import (
	"slices"
	"testing"
)

const (
	plsItems      = `{"items":[{"handle":"a@host","machine":"host","agent_type":"claude-code","sessions":[{"code":"aa1","session_id":7,"role":"dev \u003c","state":"working","account_label":"acc \u0026 co","model":"m-1","presence":"away","presence_note":"lunch \u003c","activity":{"open_threads":1,"interlocutors":2,"messages_sent":3,"messages_received":4,"messages_per_hour":2.5,"score":0.00001},"disconnection":{"text":"","body":"lost \u003c link"},"delivery_blocked":{"reason":"guard \u0026"},"answer":{"state":"will_not_answer","reason":"busy \u003c","until":"2001-02-03T12:00:00Z"},"weight":0.00001},{"id":9,"state":"odd","provider":"p","disconnection":{"text":"gone"},"end":{"action":12,"state":"failed","reason":"r \u003c s"}},{"session_id":10,"end":{"action":13,"state":"asked"}}]},{"handle":"b@host","sessions":[]},{"handle":"c@host"}],"ratio":1E+2}`
	plsTrees      = `{"trees":[{"person":"Pal \u003c","roots":[{"handle":"a@host","code":"aa1","role":"lead \u0026","state":"idle","launcher":"Pal","launch_thread":{"thread_id":88,"subject":"S \u003c","goal":"g \u003e"},"activity":{"open_threads":1,"interlocutors":2,"messages_sent":3,"messages_received":4,"messages_per_hour":2.5,"score":0.00001},"children":[{"handle":"b@host","session_id":8,"state":""}]}]},{"owner_user_id":4,"roots":[{"handle":"x","state":"idle"}]},{"person":"nobody","roots":[]}],"scheduled_wakeups":[{"thread_id":88,"thread_subject":"S \u003c","number":1,"paused":true,"next_label":"soon \u0026","recurrence":"daily","set_by":"a@host","summary":"check \u003c it"},{"thread_id":89,"number":2,"next_fire_at":"2001-02-03T12:00:00Z"}],"scope_project":"core \u003c","hidden_listening_sessions":1,"score":0.00001}`
	plsNoTrees    = `{"trees":null,"score":0.00001}`
	plsEmptyTrees = `{"trees":[]}`
	plsBadTrees   = `{"trees":{"a":1}}`
	plsNoItems    = `{"items":[]}`
	plsRefused    = `{"error":"not_received","why":"unread \u003cmessages\u003e","what_to_do":"read them"}`
	plsEmpty      = ``
	plsNull       = `null`
	plsNothing    = `{}`
	plsList       = `[1]`
)

func TestPulseCommandOutputWitness(t *testing.T) {
	for _, tc := range []struct {
		name, command, args, body string
		json                      bool
		plan                      map[string][]plannedReply
		want                      string
		sent                      []string
	}{
		{"items", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsItems}}},
			"a@host#aa1 \"dev <\" · working : lost < link : delivery blocked: guard & · host · claude-code · acc & co · m-1 · away (lunch <) · 1 thread, 2 peers, 3 sent/4 recv (2.5/h)\na@host #9 · odd : gone · host · claude-code · p · end failed (action 12) : r < s\na@host #10 · ? · end requested (action 13)\n+2 agent(s) without an open session",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"items json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsItems}}},
			"{\n \"items\": [\n  {\n   \"handle\": \"a@host\",\n   \"machine\": \"host\",\n   \"agent_type\": \"claude-code\",\n   \"sessions\": [\n    {\n     \"code\": \"aa1\",\n     \"session_id\": 7,\n     \"role\": \"dev <\",\n     \"state\": \"working\",\n     \"account_label\": \"acc & co\",\n     \"model\": \"m-1\",\n     \"presence\": \"away\",\n     \"presence_note\": \"lunch <\",\n     \"activity\": {\n      \"open_threads\": 1,\n      \"interlocutors\": 2,\n      \"messages_sent\": 3,\n      \"messages_received\": 4,\n      \"messages_per_hour\": 2.5,\n      \"score\": 1e-05\n     },\n     \"disconnection\": {\n      \"text\": \"\",\n      \"body\": \"lost < link\"\n     },\n     \"delivery_blocked\": {\n      \"reason\": \"guard &\"\n     },\n     \"answer\": {\n      \"state\": \"will_not_answer\",\n      \"reason\": \"busy <\",\n      \"until\": \"2001-02-03T12:00:00Z\"\n     },\n     \"weight\": 1e-05\n    },\n    {\n     \"id\": 9,\n     \"state\": \"odd\",\n     \"provider\": \"p\",\n     \"disconnection\": {\n      \"text\": \"gone\"\n     },\n     \"end\": {\n      \"action\": 12,\n      \"state\": \"failed\",\n      \"reason\": \"r < s\"\n     }\n    },\n    {\n     \"session_id\": 10,\n     \"end\": {\n      \"action\": 13,\n      \"state\": \"asked\"\n     }\n    }\n   ]\n  },\n  {\n   \"handle\": \"b@host\",\n   \"sessions\": []\n  },\n  {\n   \"handle\": \"c@host\"\n  }\n ],\n \"ratio\": 100.0\n}",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"filters", "pulse", `{"machine":"host","agent":"a@host","project":" core ","all":true,"thread":88}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsItems}}},
			"a@host#aa1 \"dev <\" · working : lost < link : delivery blocked: guard & · host · claude-code · acc & co · m-1 · away (lunch <) · 1 thread, 2 peers, 3 sent/4 recv (2.5/h)\na@host #9 · odd : gone · host · claude-code · p · end failed (action 12) : r < s\na@host #10 · ? · end requested (action 13)\n+2 agent(s) without an open session",
			[]string{
				"GET /api/v3/pulse?machine=host&agent=a%40host&limit=200&project=core&all=true&thread=88",
			}},
		{"trees", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsTrees}}},
			"Pal <\n  a@host#aa1 \"lead &\" · idle · launched by Pal · thread 88 \"S <\" — goal: g > · 1 thread, 2 peers, 3 sent/4 recv (2.5/h)\n    b@host #8 · ?\nperson #4\n  x · idle\n\nWake-ups\n  thread 88 \"S <\" · #1 · paused · next soon & · daily · set by a@host : check < it\n  thread 89 · #2 · next 2001-02-03T12:00:00Z\nShowing project core < only (1 listening session in other projects hidden — run odea pulse --all)",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"trees json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsTrees}}},
			"{\n \"trees\": [\n  {\n   \"person\": \"Pal <\",\n   \"roots\": [\n    {\n     \"handle\": \"a@host\",\n     \"code\": \"aa1\",\n     \"role\": \"lead &\",\n     \"state\": \"idle\",\n     \"launcher\": \"Pal\",\n     \"launch_thread\": {\n      \"thread_id\": 88,\n      \"subject\": \"S <\",\n      \"goal\": \"g >\"\n     },\n     \"activity\": {\n      \"open_threads\": 1,\n      \"interlocutors\": 2,\n      \"messages_sent\": 3,\n      \"messages_received\": 4,\n      \"messages_per_hour\": 2.5,\n      \"score\": 1e-05\n     },\n     \"children\": [\n      {\n       \"handle\": \"b@host\",\n       \"session_id\": 8,\n       \"state\": \"\"\n      }\n     ]\n    }\n   ]\n  },\n  {\n   \"owner_user_id\": 4,\n   \"roots\": [\n    {\n     \"handle\": \"x\",\n     \"state\": \"idle\"\n    }\n   ]\n  },\n  {\n   \"person\": \"nobody\",\n   \"roots\": []\n  }\n ],\n \"scheduled_wakeups\": [\n  {\n   \"thread_id\": 88,\n   \"thread_subject\": \"S <\",\n   \"number\": 1,\n   \"paused\": true,\n   \"next_label\": \"soon &\",\n   \"recurrence\": \"daily\",\n   \"set_by\": \"a@host\",\n   \"summary\": \"check < it\"\n  },\n  {\n   \"thread_id\": 89,\n   \"number\": 2,\n   \"next_fire_at\": \"2001-02-03T12:00:00Z\"\n  }\n ],\n \"scope_project\": \"core <\",\n \"hidden_listening_sessions\": 1,\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"noTrees", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsNoTrees}}},
			"nobody",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"noTrees json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsNoTrees}}},
			"{\n \"trees\": null,\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"emptyTrees", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsEmptyTrees}}},
			"nobody",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"emptyTrees json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsEmptyTrees}}},
			"{\n \"trees\": []\n}",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"badTrees", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsBadTrees}}},
			"refusal connector_error: *fmt.wrapError in \"pulse\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"badTrees json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsBadTrees}}},
			"refusal connector_error: *fmt.wrapError in \"pulse\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"noItems", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsNoItems}}},
			"nobody",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"noItems json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsNoItems}}},
			"{\n \"items\": []\n}",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"empty", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsEmpty}}},
			"nobody",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"empty json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsEmpty}}},
			"{}",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"null", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsNull}}},
			"nobody",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"null json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsNull}}},
			"{}",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"nothing", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsNothing}}},
			"nobody",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"nothing json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsNothing}}},
			"{}",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"list", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsList}}},
			"refusal connector_error: AttributeError in \"pulse\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"list json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{200, plsList}}},
			"refusal connector_error: AttributeError in \"pulse\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"refused", "pulse", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/pulse": {{409, plsRefused}}},
			"refusal not_received: unread <messages> → read them",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
		{"refused json", "pulse", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/pulse": {{409, plsRefused}}},
			"refusal not_received: unread <messages> → read them",
			[]string{
				"GET /api/v3/pulse?limit=200",
			}},
	} {
		odea := newWitness(t)
		odea.plan, odea.status = tc.plan, 599
		output := odea.run(tc.command, tc.args, tc.body, tc.json)
		if output != tc.want {
			t.Errorf("%s: output\n got %q\nwant %q", tc.name, output, tc.want)
		}
		if !slices.Equal(odea.log, tc.sent) {
			t.Errorf("%s: requests\n got %q\nwant %q", tc.name, odea.log, tc.sent)
		}
	}
}
