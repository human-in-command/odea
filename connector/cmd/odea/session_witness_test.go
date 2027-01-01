package main

import (
	"slices"
	"testing"
)

const (
	sesCaps         = `{"metrics":{"state":"ok","model":"m \u003c","used":430000,"max":1000000,"percent":43,"age_seconds":400,"in_turn":true,"score":0.00001},"effort":{"level":"high \u003c","source":"launch"},"usage":{"input":1200,"output":30,"cache_read":0,"requests":4,"at":"2001-02-03T10:00:00Z"},"quota":{"tool_account":"acc \u0026","windows":[{"window":"5h","utilization":12.5,"resets_at":"2001-02-03T12:00:00Z"},{"window":"cost","utilization":0.00001,"unit":"amount"}]},"launched":[{"handle":"b@host","code":"bb1","role":"dev \u003c","state":"working"}],"capabilities":{"zeta":{"state":"no","reason":"not \u003c here"},"alpha":{"state":"yes","via":"hook \u0026"},"beta":{"state":"yes"}},"source":"connector","ratio":1E+2}`
	sesBareCaps     = `{"metrics":{},"capabilities":{}}`
	sesFloatCaps    = `{"metrics":{"model":"m","used":10,"percent":12.5,"in_turn":false,"state":"ok"}}`
	sesSession      = `{"id":7,"role":"lead \u003c","score":0.00001}`
	sesWelcome      = `{"text":"hello \u003c \u0026 world\n\n","score":0.00001}`
	sesServed       = `{"body":"sheet \u003c text","served_at":"2001-02-03T10:00:00Z","tool":"claude-code","characters":12,"max_characters":100,"short":true,"score":0.00001}`
	sesServedBare   = `{"body":"b","tool":"t"}`
	sesEffort       = `{"id":31,"state":"queued \u003c","score":0.00001}`
	sesEffortString = `{"id":"x\u003c"}`
	sesRelay        = `{"handoff":{"id":12,"state":"launched"},"line":"successor \u003c spawned","score":0.00001}`
	sesAbandoned    = `{"handoff":{"id":12,"state":"abandoned","reason":"no \u0026 room"}}`
	sesSignaled     = `{"to":"b@host \u003c","score":0.00001}`
	sesCrumbs       = `{"items":[{"id":1,"created_at":"2001-02-03T10:00:00Z","line":"did \u003c it","weight":0.00001},{"id":2,"created_at":"2001-02-03T11:00:00Z","line":"then \u0026"}],"has_more":false,"next_cursor":null}`
	sesCrumbsMore   = `{"items":[{"id":1,"created_at":"2001-02-03T10:00:00Z","line":"a"}],"has_more":true,"next_cursor":41}`
	sesCrumbsString = `{"items":[],"has_more":true,"next_cursor":"c\u003c1"}`
	sesNoItems      = `{"items":[]}`
	sesRefused      = `{"error":"not_received","why":"unread \u003cmessages\u003e","what_to_do":"read them"}`
	sesEmpty        = ``
	sesNull         = `null`
	sesFalse        = `false`
	sesNothing      = `{}`
	sesList         = `[1]`
)

func TestSessionCommandsOutputWitness(t *testing.T) {
	for _, tc := range []struct {
		name, command, args, body string
		json                      bool
		plan                      map[string][]plannedReply
		want                      string
		sent                      []string
	}{
		{"whoami caps", "whoami", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesCaps}}},
			"pal@host#ab2cd (session #7, claude-code) — recognized by code (-s)\ncontext: no measurement (the tool does not give it)\nsessions spawned, still alive (1) — to terminate when their lot is delivered: odea terminate --action <n>\n  #0 \"dev <\" (#bb1) · not declared yet",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami caps json", "whoami", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesCaps}}},
			"{\n \"session_id\": 7,\n \"code\": \"ab2cd\",\n \"agent_type\": \"claude-code\",\n \"source\": \"code\",\n \"detail\": \"-s\",\n \"mesures\": {\n  \"state\": \"ok\",\n  \"model\": \"m \\u003c\",\n  \"used\": 430000,\n  \"max\": 1000000,\n  \"percent\": 43,\n  \"age_seconds\": 400,\n  \"in_turn\": true,\n  \"score\": 1e-05\n },\n \"lancees\": [\n  {\n   \"handle\": \"b@host\",\n   \"code\": \"bb1\",\n   \"role\": \"dev \\u003c\",\n   \"state\": \"working\"\n  }\n ]\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context caps", "context", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesCaps}}},
			"m < · effort high < (asked at spawn) · in a turn\ntokens since the start: 1,200 input · 30 output · 0 cache read · 4 requests (read at 03/02 11:00)\nquota acc &: 5h 12% (reset 03/02 13:00) · cost 1e-05",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context caps json", "context", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesCaps}}},
			"{\n \"metrics\": {\n  \"state\": \"ok\",\n  \"model\": \"m <\",\n  \"used\": 430000,\n  \"max\": 1000000,\n  \"percent\": 43,\n  \"age_seconds\": 400,\n  \"in_turn\": true,\n  \"score\": 1e-05\n },\n \"effort\": {\n  \"level\": \"high <\",\n  \"source\": \"launch\"\n },\n \"usage\": {\n  \"input\": 1200,\n  \"output\": 30,\n  \"cache_read\": 0,\n  \"requests\": 4,\n  \"at\": \"2001-02-03T10:00:00Z\"\n },\n \"quota\": {\n  \"tool_account\": \"acc &\",\n  \"windows\": [\n   {\n    \"window\": \"5h\",\n    \"utilization\": 12.5,\n    \"resets_at\": \"2001-02-03T12:00:00Z\"\n   },\n   {\n    \"window\": \"cost\",\n    \"utilization\": 1e-05,\n    \"unit\": \"amount\"\n   }\n  ]\n },\n \"launched\": [\n  {\n   \"handle\": \"b@host\",\n   \"code\": \"bb1\",\n   \"role\": \"dev <\",\n   \"state\": \"working\"\n  }\n ],\n \"capabilities\": {\n  \"zeta\": {\n   \"state\": \"no\",\n   \"reason\": \"not < here\"\n  },\n  \"alpha\": {\n   \"state\": \"yes\",\n   \"via\": \"hook &\"\n  },\n  \"beta\": {\n   \"state\": \"yes\"\n  }\n },\n \"source\": \"connector\",\n \"ratio\": 100.0\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami bareCaps", "whoami", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesBareCaps}}},
			"pal@host#ab2cd (session #7, claude-code) — recognized by code (-s)\ncontext: no measurement (the tool does not give it)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami bareCaps json", "whoami", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesBareCaps}}},
			"{\n \"session_id\": 7,\n \"code\": \"ab2cd\",\n \"agent_type\": \"claude-code\",\n \"source\": \"code\",\n \"detail\": \"-s\",\n \"mesures\": {}\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context bareCaps", "context", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesBareCaps}}},
			"unknown model",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context bareCaps json", "context", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesBareCaps}}},
			"{\n \"metrics\": {},\n \"capabilities\": {}\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami floatCaps", "whoami", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesFloatCaps}}},
			"pal@host#ab2cd (session #7, claude-code) — recognized by code (-s)\ncontext: no measurement (the tool does not give it)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami floatCaps json", "whoami", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesFloatCaps}}},
			"{\n \"session_id\": 7,\n \"code\": \"ab2cd\",\n \"agent_type\": \"claude-code\",\n \"source\": \"code\",\n \"detail\": \"-s\",\n \"mesures\": {\n  \"model\": \"m\",\n  \"used\": 10,\n  \"percent\": 12.5,\n  \"in_turn\": false,\n  \"state\": \"ok\"\n }\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context floatCaps", "context", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesFloatCaps}}},
			"m · at rest",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context floatCaps json", "context", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesFloatCaps}}},
			"{\n \"metrics\": {\n  \"model\": \"m\",\n  \"used\": 10,\n  \"percent\": 12.5,\n  \"in_turn\": false,\n  \"state\": \"ok\"\n }\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami empty", "whoami", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesEmpty}}},
			"pal@host#ab2cd (session #7, claude-code) — recognized by code (-s)\ncontext: no measurement (the tool does not give it)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami empty json", "whoami", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesEmpty}}},
			"{\n \"session_id\": 7,\n \"code\": \"ab2cd\",\n \"agent_type\": \"claude-code\",\n \"source\": \"code\",\n \"detail\": \"-s\",\n \"mesures\": null\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami null", "whoami", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNull}}},
			"pal@host#ab2cd (session #7, claude-code) — recognized by code (-s)\ncontext: no measurement (the tool does not give it)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami null json", "whoami", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNull}}},
			"{\n \"session_id\": 7,\n \"code\": \"ab2cd\",\n \"agent_type\": \"claude-code\",\n \"source\": \"code\",\n \"detail\": \"-s\",\n \"mesures\": null\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami false", "whoami", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesFalse}}},
			"pal@host#ab2cd (session #7, claude-code) — recognized by code (-s)\ncontext: no measurement (the tool does not give it)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami false json", "whoami", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesFalse}}},
			"{\n \"session_id\": 7,\n \"code\": \"ab2cd\",\n \"agent_type\": \"claude-code\",\n \"source\": \"code\",\n \"detail\": \"-s\",\n \"mesures\": null\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami nothing", "whoami", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNothing}}},
			"pal@host#ab2cd (session #7, claude-code) — recognized by code (-s)\ncontext: no measurement (the tool does not give it)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami nothing json", "whoami", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNothing}}},
			"{\n \"session_id\": 7,\n \"code\": \"ab2cd\",\n \"agent_type\": \"claude-code\",\n \"source\": \"code\",\n \"detail\": \"-s\",\n \"mesures\": null\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami list", "whoami", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesList}}},
			"pal@host#ab2cd (session #7, claude-code) — recognized by code (-s)\ncontext: unknown (Odea did not answer)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami list json", "whoami", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesList}}},
			"{\n \"session_id\": 7,\n \"code\": \"ab2cd\",\n \"agent_type\": \"claude-code\",\n \"source\": \"code\",\n \"detail\": \"-s\",\n \"mesures\": null\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami refused", "whoami", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{403, sesRefused}}},
			"pal@host#ab2cd (session #7, claude-code) — recognized by code (-s)\ncontext: unknown (Odea did not answer)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"whoami refused json", "whoami", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{403, sesRefused}}},
			"{\n \"session_id\": 7,\n \"code\": \"ab2cd\",\n \"agent_type\": \"claude-code\",\n \"source\": \"code\",\n \"detail\": \"-s\",\n \"mesures\": null\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context empty", "context", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesEmpty}}},
			"no measurement for this session (the connector has not measured it yet)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context empty json", "context", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesEmpty}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context null", "context", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNull}}},
			"no measurement for this session (the connector has not measured it yet)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context null json", "context", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNull}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context false", "context", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesFalse}}},
			"no measurement for this session (the connector has not measured it yet)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context false json", "context", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesFalse}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context nothing", "context", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNothing}}},
			"no measurement for this session (the connector has not measured it yet)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context nothing json", "context", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNothing}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context list", "context", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"context\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context list json", "context", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"context\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context refused", "context", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{403, sesRefused}}},
			"refusal not_received: unread <messages> → read them",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"context refused json", "context", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{403, sesRefused}}},
			"refusal not_received: unread <messages> → read them",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities", "capabilities", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesCaps}}},
			"session 7: 2 yes, 1 no\nno zeta: not < here",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities json", "capabilities", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesCaps}}},
			"{\n \"metrics\": {\n  \"state\": \"ok\",\n  \"model\": \"m <\",\n  \"used\": 430000,\n  \"max\": 1000000,\n  \"percent\": 43,\n  \"age_seconds\": 400,\n  \"in_turn\": true,\n  \"score\": 1e-05\n },\n \"effort\": {\n  \"level\": \"high <\",\n  \"source\": \"launch\"\n },\n \"usage\": {\n  \"input\": 1200,\n  \"output\": 30,\n  \"cache_read\": 0,\n  \"requests\": 4,\n  \"at\": \"2001-02-03T10:00:00Z\"\n },\n \"quota\": {\n  \"tool_account\": \"acc &\",\n  \"windows\": [\n   {\n    \"window\": \"5h\",\n    \"utilization\": 12.5,\n    \"resets_at\": \"2001-02-03T12:00:00Z\"\n   },\n   {\n    \"window\": \"cost\",\n    \"utilization\": 1e-05,\n    \"unit\": \"amount\"\n   }\n  ]\n },\n \"launched\": [\n  {\n   \"handle\": \"b@host\",\n   \"code\": \"bb1\",\n   \"role\": \"dev <\",\n   \"state\": \"working\"\n  }\n ],\n \"capabilities\": {\n  \"zeta\": {\n   \"state\": \"no\",\n   \"reason\": \"not < here\"\n  },\n  \"alpha\": {\n   \"state\": \"yes\",\n   \"via\": \"hook &\"\n  },\n  \"beta\": {\n   \"state\": \"yes\"\n  }\n },\n \"source\": \"connector\",\n \"ratio\": 100.0\n}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities all of another", "capabilities", `{"session":9,"all":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/9/capabilities": {{200, sesCaps}}},
			"session 9: 2 yes, 1 no\nno zeta: not < here\nyes alpha : hook &\nyes beta",
			[]string{
				"GET /api/v3/sessions/9/capabilities",
			}},
		{"capabilities all of another json", "capabilities", `{"session":9,"all":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/9/capabilities": {{200, sesCaps}}},
			"{\n \"metrics\": {\n  \"state\": \"ok\",\n  \"model\": \"m <\",\n  \"used\": 430000,\n  \"max\": 1000000,\n  \"percent\": 43,\n  \"age_seconds\": 400,\n  \"in_turn\": true,\n  \"score\": 1e-05\n },\n \"effort\": {\n  \"level\": \"high <\",\n  \"source\": \"launch\"\n },\n \"usage\": {\n  \"input\": 1200,\n  \"output\": 30,\n  \"cache_read\": 0,\n  \"requests\": 4,\n  \"at\": \"2001-02-03T10:00:00Z\"\n },\n \"quota\": {\n  \"tool_account\": \"acc &\",\n  \"windows\": [\n   {\n    \"window\": \"5h\",\n    \"utilization\": 12.5,\n    \"resets_at\": \"2001-02-03T12:00:00Z\"\n   },\n   {\n    \"window\": \"cost\",\n    \"utilization\": 1e-05,\n    \"unit\": \"amount\"\n   }\n  ]\n },\n \"launched\": [\n  {\n   \"handle\": \"b@host\",\n   \"code\": \"bb1\",\n   \"role\": \"dev <\",\n   \"state\": \"working\"\n  }\n ],\n \"capabilities\": {\n  \"zeta\": {\n   \"state\": \"no\",\n   \"reason\": \"not < here\"\n  },\n  \"alpha\": {\n   \"state\": \"yes\",\n   \"via\": \"hook &\"\n  },\n  \"beta\": {\n   \"state\": \"yes\"\n  }\n },\n \"source\": \"connector\",\n \"ratio\": 100.0\n}",
			[]string{
				"GET /api/v3/sessions/9/capabilities",
			}},
		{"capabilities empty", "capabilities", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesEmpty}}},
			"session 7: 0 yes, 0 no (nothing declared by a connector)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities empty json", "capabilities", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesEmpty}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities null", "capabilities", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNull}}},
			"session 7: 0 yes, 0 no (nothing declared by a connector)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities null json", "capabilities", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNull}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities false", "capabilities", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesFalse}}},
			"session 7: 0 yes, 0 no (nothing declared by a connector)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities false json", "capabilities", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesFalse}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities nothing", "capabilities", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNothing}}},
			"session 7: 0 yes, 0 no (nothing declared by a connector)",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities nothing json", "capabilities", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesNothing}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities list", "capabilities", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"capabilities\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"capabilities list json", "capabilities", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/capabilities": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"capabilities\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/sessions/7/capabilities",
			}},
		{"role", "role", `{"role":"dev <&>"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesSession}}},
			"ok role \"lead <\"",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role json", "role", `{"role":"dev <&>"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesSession}}},
			"{\n \"id\": 7,\n \"role\": \"lead <\",\n \"score\": 1e-05\n}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role refused", "role", `{"role":"dev <&>"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{409, sesRefused}}},
			"refusal not_received: unread <messages> → read them",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role empty", "role", `{"role":"dev <&>"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesEmpty}}},
			"ok role \"dev <&>\"",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role empty json", "role", `{"role":"dev <&>"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesEmpty}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role null", "role", `{"role":"dev <&>"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNull}}},
			"ok role \"dev <&>\"",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role null json", "role", `{"role":"dev <&>"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNull}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role false", "role", `{"role":"dev <&>"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesFalse}}},
			"ok role \"dev <&>\"",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role false json", "role", `{"role":"dev <&>"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesFalse}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role nothing", "role", `{"role":"dev <&>"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNothing}}},
			"ok role \"dev <&>\"",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role nothing json", "role", `{"role":"dev <&>"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNothing}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role list", "role", `{"role":"dev <&>"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"role\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role list json", "role", `{"role":"dev <&>"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"role\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":\"dev <&>\"}",
			}},
		{"role cleared", "role", `{"clear":true}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesSession}}},
			"ok role cleared",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared json", "role", `{"clear":true}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesSession}}},
			"{\n \"id\": 7,\n \"role\": \"lead <\",\n \"score\": 1e-05\n}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared refused", "role", `{"clear":true}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{409, sesRefused}}},
			"refusal not_received: unread <messages> → read them",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared empty", "role", `{"clear":true}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesEmpty}}},
			"ok role cleared",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared empty json", "role", `{"clear":true}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesEmpty}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared null", "role", `{"clear":true}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNull}}},
			"ok role cleared",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared null json", "role", `{"clear":true}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNull}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared false", "role", `{"clear":true}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesFalse}}},
			"ok role cleared",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared false json", "role", `{"clear":true}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesFalse}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared nothing", "role", `{"clear":true}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNothing}}},
			"ok role cleared",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared nothing json", "role", `{"clear":true}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNothing}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared list", "role", `{"clear":true}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"role\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"role cleared list json", "role", `{"clear":true}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"role\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"PATCH /api/v3/sessions/7 {\"role\":null}",
			}},
		{"presence", "presence", `{"state":"away","note":"lunch <"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesSession}}},
			"ok presence: away (lunch <)",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence json", "presence", `{"state":"away","note":"lunch <"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesSession}}},
			"{\n \"id\": 7,\n \"role\": \"lead <\",\n \"score\": 1e-05\n}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence refused", "presence", `{"state":"away","note":"lunch <"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{409, sesRefused}}},
			"refusal not_received: unread <messages> → read them",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence empty", "presence", `{"state":"away","note":"lunch <"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesEmpty}}},
			"ok presence: away (lunch <)",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence empty json", "presence", `{"state":"away","note":"lunch <"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesEmpty}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence null", "presence", `{"state":"away","note":"lunch <"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNull}}},
			"ok presence: away (lunch <)",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence null json", "presence", `{"state":"away","note":"lunch <"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNull}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence false", "presence", `{"state":"away","note":"lunch <"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesFalse}}},
			"ok presence: away (lunch <)",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence false json", "presence", `{"state":"away","note":"lunch <"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesFalse}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence nothing", "presence", `{"state":"away","note":"lunch <"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNothing}}},
			"ok presence: away (lunch <)",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence nothing json", "presence", `{"state":"away","note":"lunch <"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNothing}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence list", "presence", `{"state":"away","note":"lunch <"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"presence\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence list json", "presence", `{"state":"away","note":"lunch <"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"presence\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":\"away\",\"presence_note\":\"lunch <\"}",
			}},
		{"presence cleared", "presence", `{"state":"clear"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesSession}}},
			"ok presence cleared",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared json", "presence", `{"state":"clear"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesSession}}},
			"{\n \"id\": 7,\n \"role\": \"lead <\",\n \"score\": 1e-05\n}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared refused", "presence", `{"state":"clear"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{409, sesRefused}}},
			"refusal not_received: unread <messages> → read them",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared empty", "presence", `{"state":"clear"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesEmpty}}},
			"ok presence cleared",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared empty json", "presence", `{"state":"clear"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesEmpty}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared null", "presence", `{"state":"clear"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNull}}},
			"ok presence cleared",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared null json", "presence", `{"state":"clear"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNull}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared false", "presence", `{"state":"clear"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesFalse}}},
			"ok presence cleared",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared false json", "presence", `{"state":"clear"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesFalse}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared nothing", "presence", `{"state":"clear"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNothing}}},
			"ok presence cleared",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared nothing json", "presence", `{"state":"clear"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesNothing}}},
			"{}",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared list", "presence", `{"state":"clear"}`, "", false,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"presence\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"presence cleared list json", "presence", `{"state":"clear"}`, "", true,
			map[string][]plannedReply{"PATCH /api/v3/sessions/7": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"presence\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"PATCH /api/v3/sessions/7 {\"presence\":null}",
			}},
		{"welcome", "welcome", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesWelcome}}},
			"hello < & world",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome json", "welcome", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesWelcome}}},
			"{\n \"text\": \"hello < & world\\n\\n\",\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome full", "welcome", `{"full":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesWelcome}}},
			"hello < & world",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command",
			}},
		{"welcome empty", "welcome", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesEmpty}}},
			"",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome empty json", "welcome", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesEmpty}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome null", "welcome", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesNull}}},
			"",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome null json", "welcome", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesNull}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome false", "welcome", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesFalse}}},
			"",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome false json", "welcome", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesFalse}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome nothing", "welcome", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesNothing}}},
			"",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome nothing json", "welcome", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesNothing}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome list", "welcome", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"welcome\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"welcome list json", "welcome", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/welcome": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"welcome\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/sessions/7/welcome?format=json&access=command&short=true",
			}},
		{"served", "welcome", `{"served":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesServed}}},
			"sheet < text\nserved at 03/02 11:00 by claude-code: 12 char. / cap 100 — short sheet, for lack of room (odea welcome --full)",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served json", "welcome", `{"served":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesServed}}},
			"{\n \"body\": \"sheet < text\",\n \"served_at\": \"2001-02-03T10:00:00Z\",\n \"tool\": \"claude-code\",\n \"characters\": 12,\n \"max_characters\": 100,\n \"short\": true,\n \"score\": 1e-05\n}",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"servedBare", "welcome", `{"served":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesServedBare}}},
			"b\nserved at ? by t:  char. / cap unknown",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"servedBare json", "welcome", `{"served":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesServedBare}}},
			"{\n \"body\": \"b\",\n \"tool\": \"t\"\n}",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served empty", "welcome", `{"served":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesEmpty}}},
			"\nserved at ? by :  char. / cap unknown",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served empty json", "welcome", `{"served":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesEmpty}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served null", "welcome", `{"served":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesNull}}},
			"\nserved at ? by :  char. / cap unknown",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served null json", "welcome", `{"served":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesNull}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served false", "welcome", `{"served":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesFalse}}},
			"\nserved at ? by :  char. / cap unknown",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served false json", "welcome", `{"served":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesFalse}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served nothing", "welcome", `{"served":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesNothing}}},
			"\nserved at ? by :  char. / cap unknown",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served nothing json", "welcome", `{"served":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesNothing}}},
			"{}",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served list", "welcome", `{"served":true}`, "", false,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"welcome\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"served list json", "welcome", `{"served":true}`, "", true,
			map[string][]plannedReply{"GET /api/v3/sessions/7/served-welcome": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"welcome\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/sessions/7/served-welcome",
			}},
		{"effort", "effort", `{"level":"high <"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesEffort}}},
			"ok switches to the effort high < at the next turn (action 31, queued <)",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high <\"}",
			}},
		{"effort approved", "effort", `{"level":"max","approved_by":12}`, "", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesEffort}}},
			"ok switches to the effort max at the next turn (action 31, queued <)",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"max\",\"approved_by\":12}",
			}},
		{"effort json", "effort", `{"level":"high <"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesEffort}}},
			"{\n \"id\": 31,\n \"state\": \"queued <\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high <\"}",
			}},
		{"effortString", "effort", `{"level":"high <"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesEffortString}}},
			"ok switches to the effort high < at the next turn (action x<, requested)",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high <\"}",
			}},
		{"effortString json", "effort", `{"level":"high <"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesEffortString}}},
			"{\n \"id\": \"x<\"\n}",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high <\"}",
			}},
		{"effort empty", "effort", `{"level":"high"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesEmpty}}},
			"ok switches to the effort high at the next turn (action ?, requested)",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high\"}",
			}},
		{"effort empty json", "effort", `{"level":"high"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesEmpty}}},
			"{}",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high\"}",
			}},
		{"effort null", "effort", `{"level":"high"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesNull}}},
			"ok switches to the effort high at the next turn (action ?, requested)",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high\"}",
			}},
		{"effort null json", "effort", `{"level":"high"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesNull}}},
			"{}",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high\"}",
			}},
		{"effort false", "effort", `{"level":"high"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesFalse}}},
			"ok switches to the effort high at the next turn (action ?, requested)",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high\"}",
			}},
		{"effort false json", "effort", `{"level":"high"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesFalse}}},
			"{}",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high\"}",
			}},
		{"effort nothing", "effort", `{"level":"high"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesNothing}}},
			"ok switches to the effort high at the next turn (action ?, requested)",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high\"}",
			}},
		{"effort nothing json", "effort", `{"level":"high"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesNothing}}},
			"{}",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high\"}",
			}},
		{"effort list", "effort", `{"level":"high"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"effort\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high\"}",
			}},
		{"effort list json", "effort", `{"level":"high"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/effort": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"effort\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"POST /api/v3/sessions/7/effort {\"reasoning\":\"high\"}",
			}},
		{"handoff-note relay", "handoff-note", `{}`, "note <&> 0.00001", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesRelay}}},
			"ok handoff note deposited (relay #12) · successor < spawned",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"note <&> 0.00001\"}",
			}},
		{"handoff-note relay json", "handoff-note", `{}`, "note <&> 0.00001", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesRelay}}},
			"{\n \"handoff\": {\n  \"id\": 12,\n  \"state\": \"launched\"\n },\n \"line\": \"successor < spawned\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"note <&> 0.00001\"}",
			}},
		{"handoff-note abandoned", "handoff-note", `{}`, "note <&> 0.00001", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesAbandoned}}},
			"handoff note kept, but relay #12 abandoned: no & room — you stay in place, go on with your work",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"note <&> 0.00001\"}",
			}},
		{"handoff-note abandoned json", "handoff-note", `{}`, "note <&> 0.00001", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesAbandoned}}},
			"{\n \"handoff\": {\n  \"id\": 12,\n  \"state\": \"abandoned\",\n  \"reason\": \"no & room\"\n }\n}",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"note <&> 0.00001\"}",
			}},
		{"handoff-note empty", "handoff-note", `{}`, "n", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesEmpty}}},
			"ok handoff note deposited (relay #) · ",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"n\"}",
			}},
		{"handoff-note empty json", "handoff-note", `{}`, "n", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesEmpty}}},
			"{}",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"n\"}",
			}},
		{"handoff-note null", "handoff-note", `{}`, "n", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesNull}}},
			"ok handoff note deposited (relay #) · ",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"n\"}",
			}},
		{"handoff-note null json", "handoff-note", `{}`, "n", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesNull}}},
			"{}",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"n\"}",
			}},
		{"handoff-note false", "handoff-note", `{}`, "n", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesFalse}}},
			"ok handoff note deposited (relay #) · ",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"n\"}",
			}},
		{"handoff-note false json", "handoff-note", `{}`, "n", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesFalse}}},
			"{}",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"n\"}",
			}},
		{"handoff-note nothing", "handoff-note", `{}`, "n", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesNothing}}},
			"ok handoff note deposited (relay #) · ",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"n\"}",
			}},
		{"handoff-note nothing json", "handoff-note", `{}`, "n", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesNothing}}},
			"{}",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"n\"}",
			}},
		{"handoff-note list", "handoff-note", `{}`, "n", false,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"handoff-note\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"n\"}",
			}},
		{"handoff-note list json", "handoff-note", `{}`, "n", true,
			map[string][]plannedReply{"POST /api/v3/sessions/7/handoff-note": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"handoff-note\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"POST /api/v3/sessions/7/handoff-note {\"note\":\"n\"}",
			}},
		{"signal", "signal", `{"address":"b@host","thread":88,"line":"look <&>"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesSignaled}}},
			"ok signaled b@host < · thread 88",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"look <&>\"}",
			}},
		{"signal json", "signal", `{"address":"b@host","thread":88,"line":"look <&>"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesSignaled}}},
			"{\n \"to\": \"b@host <\",\n \"score\": 1e-05\n}",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"look <&>\"}",
			}},
		{"signal empty", "signal", `{"address":"b@host","thread":88,"line":"l"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesEmpty}}},
			"ok signaled b@host · thread 88",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"l\"}",
			}},
		{"signal empty json", "signal", `{"address":"b@host","thread":88,"line":"l"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesEmpty}}},
			"{}",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"l\"}",
			}},
		{"signal null", "signal", `{"address":"b@host","thread":88,"line":"l"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesNull}}},
			"ok signaled b@host · thread 88",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"l\"}",
			}},
		{"signal null json", "signal", `{"address":"b@host","thread":88,"line":"l"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesNull}}},
			"{}",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"l\"}",
			}},
		{"signal false", "signal", `{"address":"b@host","thread":88,"line":"l"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesFalse}}},
			"ok signaled b@host · thread 88",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"l\"}",
			}},
		{"signal false json", "signal", `{"address":"b@host","thread":88,"line":"l"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesFalse}}},
			"{}",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"l\"}",
			}},
		{"signal nothing", "signal", `{"address":"b@host","thread":88,"line":"l"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesNothing}}},
			"ok signaled b@host · thread 88",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"l\"}",
			}},
		{"signal nothing json", "signal", `{"address":"b@host","thread":88,"line":"l"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesNothing}}},
			"{}",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"l\"}",
			}},
		{"signal list", "signal", `{"address":"b@host","thread":88,"line":"l"}`, "", false,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"signal\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"l\"}",
			}},
		{"signal list json", "signal", `{"address":"b@host","thread":88,"line":"l"}`, "", true,
			map[string][]plannedReply{"POST /api/v3/breadcrumbs": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"signal\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"POST /api/v3/breadcrumbs {\"to\":\"b@host\",\"thread_id\":88,\"line\":\"l\"}",
			}},
		{"breadcrumbs since crumbs", "breadcrumbs", `{"since":3}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesCrumbs}}},
			"#1 03/02 11:00 did < it\n#2 03/02 12:00 then &",
			[]string{
				"GET /api/v3/breadcrumbs?after=3&limit=50",
			}},
		{"breadcrumbs since crumbs json", "breadcrumbs", `{"since":3}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesCrumbs}}},
			"{\n \"items\": [\n  {\n   \"id\": 1,\n   \"created_at\": \"2001-02-03T10:00:00Z\",\n   \"line\": \"did \\u003c it\",\n   \"weight\": 1e-05\n  },\n  {\n   \"id\": 2,\n   \"created_at\": \"2001-02-03T11:00:00Z\",\n   \"line\": \"then \\u0026\"\n  }\n ]\n}",
			[]string{
				"GET /api/v3/breadcrumbs?after=3&limit=50",
			}},
		{"breadcrumbs since crumbsString", "breadcrumbs", `{"since":3}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesCrumbsString}}},
			"(more: odea breadcrumbs --since c<1)",
			[]string{
				"GET /api/v3/breadcrumbs?after=3&limit=50",
			}},
		{"breadcrumbs since crumbsString json", "breadcrumbs", `{"since":3}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesCrumbsString}}},
			"{\n \"items\": []\n}",
			[]string{
				"GET /api/v3/breadcrumbs?after=3&limit=50",
			}},
		{"breadcrumbs since noItems", "breadcrumbs", `{"since":3}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesNoItems}}},
			"nothing",
			[]string{
				"GET /api/v3/breadcrumbs?after=3&limit=50",
			}},
		{"breadcrumbs since noItems json", "breadcrumbs", `{"since":3}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesNoItems}}},
			"{\n \"items\": []\n}",
			[]string{
				"GET /api/v3/breadcrumbs?after=3&limit=50",
			}},
		{"breadcrumbs since more", "breadcrumbs", `{"since":3}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesCrumbsMore}}},
			"#1 03/02 11:00 a\n(more: odea breadcrumbs --since 41)",
			[]string{
				"GET /api/v3/breadcrumbs?after=3&limit=50",
			}},
		{"breadcrumbs since more json", "breadcrumbs", `{"since":3}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesCrumbsMore}}},
			"{\n \"items\": [\n  {\n   \"id\": 1,\n   \"created_at\": \"2001-02-03T10:00:00Z\",\n   \"line\": \"a\"\n  }\n ]\n}",
			[]string{
				"GET /api/v3/breadcrumbs?after=3&limit=50",
			}},
		{"breadcrumbs pages", "breadcrumbs", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesCrumbsMore}, {200, sesCrumbs}}},
			"#1 03/02 11:00 a\n#1 03/02 11:00 did < it\n#2 03/02 12:00 then &",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
				"GET /api/v3/breadcrumbs?after=41&limit=200",
			}},
		{"breadcrumbs pages json", "breadcrumbs", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesCrumbsMore}, {200, sesCrumbs}}},
			"{\n \"items\": [\n  {\n   \"id\": 1,\n   \"created_at\": \"2001-02-03T10:00:00Z\",\n   \"line\": \"a\"\n  },\n  {\n   \"id\": 1,\n   \"created_at\": \"2001-02-03T10:00:00Z\",\n   \"line\": \"did \\u003c it\",\n   \"weight\": 1e-05\n  },\n  {\n   \"id\": 2,\n   \"created_at\": \"2001-02-03T11:00:00Z\",\n   \"line\": \"then \\u0026\"\n  }\n ]\n}",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
				"GET /api/v3/breadcrumbs?after=41&limit=200",
			}},
		{"breadcrumbs refused", "breadcrumbs", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{403, sesRefused}}},
			"refusal not_received: unread <messages> → read them",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs refused json", "breadcrumbs", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{403, sesRefused}}},
			"refusal not_received: unread <messages> → read them",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs empty", "breadcrumbs", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesEmpty}}},
			"nothing",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs empty json", "breadcrumbs", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesEmpty}}},
			"{\n \"items\": []\n}",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs null", "breadcrumbs", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesNull}}},
			"nothing",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs null json", "breadcrumbs", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesNull}}},
			"{\n \"items\": []\n}",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs false", "breadcrumbs", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesFalse}}},
			"nothing",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs false json", "breadcrumbs", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesFalse}}},
			"{\n \"items\": []\n}",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs nothing", "breadcrumbs", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesNothing}}},
			"nothing",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs nothing json", "breadcrumbs", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesNothing}}},
			"{\n \"items\": []\n}",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs list", "breadcrumbs", `{}`, "", false,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"breadcrumbs\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
			}},
		{"breadcrumbs list json", "breadcrumbs", `{}`, "", true,
			map[string][]plannedReply{"GET /api/v3/breadcrumbs": {{200, sesList}}},
			"refusal connector_error: AttributeError in \"breadcrumbs\" → retry; if it comes back, tell the machine's owner",
			[]string{
				"GET /api/v3/breadcrumbs?limit=200",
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
