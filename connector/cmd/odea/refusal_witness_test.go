package main

import (
	"slices"
	"testing"
)

const (
	refusalCanonical = `{"zz":"keep \u003c \u0026 é","error":"quota","why":"no \u003cquota\u003e left","what_to_do":"wait \u0026 retry","score":0.00001,"many":[1.50,{}]}`
	refusalFallback  = `{"z_first":true,"error":42,"why":"numeric \u003cerror\u003e","what_to_do":"handle","details":"not an object","fields":"bad","ratio":0.00001}`
	refusalBadUTF8   = "{\"zz\":1,\"error\":\"bad\",\"why\":\"a\xffb\",\"what_to_do\":\"fix\"}"
	refusalUnread    = `{"error":"not_received","why":"2 unread \u003cmsg\u003e","what_to_do":"read"}`
	refusalGoal      = `{"error":"goal_review_required","why":"10 reminders went by without a review of the goal of thread 88, last reviewed 2026-12-01: \"Ship the importer\". Nothing is recorded.","what_to_do":"Change it with ` + "`odea goal 88 \\\"<stable deliverable or scope>\\\"`" + `, or confirm it still holds with ` + "`odea goal 88 --confirm`" + `, then send again."}`
	refusalGone      = `{"error":"attachment_removed","why":"gone \u003cnow\u003e","what_to_do":"ask again"}`
)

func TestRefusalBodiesOutputWitness(t *testing.T) {
	for _, testCase := range []struct {
		name, command, args, body, route, reply string
		status                                  int
		json                                    bool
		want                                    string
		sent                                    []string
	}{
		{
			"invite canonical", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", refusalCanonical, 409, false,
			"b@host : refusal quota: no <quota> left → wait & retry",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite canonical json", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", refusalCanonical, 409, true,
			"[\n {\n  \"zz\": \"keep < & é\",\n  \"error\": \"quota\",\n  \"why\": \"no <quota> left\",\n  \"what_to_do\": \"wait & retry\",\n  \"score\": 1e-05,\n  \"many\": [\n   1.5,\n   {}\n  ]\n }\n]",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite fallback", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", refusalFallback, 422, false,
			"b@host : refusal 42.0: numeric <error> → handle",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite fallback json", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", refusalFallback, 422, true,
			"[\n {\n  \"z_first\": true,\n  \"error\": 42,\n  \"why\": \"numeric <error>\",\n  \"what_to_do\": \"handle\",\n  \"details\": \"not an object\",\n  \"fields\": \"bad\",\n  \"ratio\": 1e-05\n }\n]",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite bad utf8", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", refusalBadUTF8, 422, false,
			"b@host : refusal bad: a\uFFFDb → fix",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite bad utf8 json", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", refusalBadUTF8, 422, true,
			"[\n {\n  \"zz\": 1,\n  \"error\": \"bad\",\n  \"why\": \"a\uFFFDb\",\n  \"what_to_do\": \"fix\"\n }\n]",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite empty object json", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", `{}`, 409, true,
			"[\n {}\n]",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite null json", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", `null`, 500, true,
			"[\n {}\n]",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite array json", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", `[1]`, 409, true,
			"[\n {}\n]",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite html", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", `<html>`, 502, false,
			"b@host : refusal http_502: HTTP 502",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite html json", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", `<html>`, 502, true,
			"[\n {}\n]",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite empty body json", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", ``, 502, true,
			"[\n {}\n]",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"invite two values json", "invite", `{"thread":88,"addresses":["b@host"],"because":"help"}`, "",
			"POST /api/v3/threads/88/participants", `{} {}`, 409, true,
			"[\n {}\n]",
			[]string{`POST /api/v3/threads/88/participants {"agent":"b@host","history":true,"reason":"help"}`},
		},
		{
			"deliver conflict canonical", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", refusalCanonical, 409, false,
			"409 Conflict (quota): no <quota> left\nwhat_to_do: wait & retry",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver conflict canonical json", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", refusalCanonical, 409, true,
			"{\n \"zz\": \"keep < & é\",\n \"error\": \"quota\",\n \"why\": \"no <quota> left\",\n \"what_to_do\": \"wait & retry\",\n \"score\": 1e-05,\n \"many\": [\n  1.5,\n  {}\n ]\n}",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver conflict fallback", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", refusalFallback, 409, false,
			"409 Conflict (42.0): numeric <error>\nwhat_to_do: handle",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver conflict fallback json", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", refusalFallback, 409, true,
			"{\n \"z_first\": true,\n \"error\": 42,\n \"why\": \"numeric <error>\",\n \"what_to_do\": \"handle\",\n \"details\": \"not an object\",\n \"fields\": \"bad\",\n \"ratio\": 1e-05\n}",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver conflict bad utf8 json", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", refusalBadUTF8, 409, true,
			"{\n \"zz\": 1,\n \"error\": \"bad\",\n \"why\": \"a\uFFFDb\",\n \"what_to_do\": \"fix\"\n}",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver conflict null json", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", `null`, 409, true,
			"{}",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver conflict array json", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", `[1]`, 409, true,
			"{}",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver conflict html", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", `<html>`, 409, false,
			"409 Conflict (http_409): HTTP 409",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver conflict html json", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", `<html>`, 409, true,
			"{}",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver conflict empty json", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", ``, 409, true,
			"{}",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver conflict two values json", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", `{} {}`, 409, true,
			"{}",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"deliver 403 json", "deliver", `{"blocked":"x"}`, "",
			"POST /api/v3/sessions/me/deliver", refusalCanonical, 403, true,
			"refusal quota: no <quota> left → wait & retry",
			[]string{`POST /api/v3/sessions/me/deliver {"blocked":"x"}`},
		},
		{
			"download refused", "attachment", `{"thread":88,"n":12}`, "",
			"GET /api/v3/threads/88/attachments/12", refusalGone, 410, false,
			"refusal attachment_removed: gone <now> → ask again",
			[]string{`GET /api/v3/threads/88/attachments/12`},
		},
		{
			"download refused json", "attachment", `{"thread":88,"n":12}`, "",
			"GET /api/v3/threads/88/attachments/12", refusalGone, 410, true,
			"refusal attachment_removed: gone <now> → ask again",
			[]string{`GET /api/v3/threads/88/attachments/12`},
		},
		{
			"download fallback", "attachment", `{"thread":88,"n":12}`, "",
			"GET /api/v3/threads/88/attachments/12", refusalFallback, 422, false,
			"refusal 42.0: numeric <error> → handle",
			[]string{`GET /api/v3/threads/88/attachments/12`},
		},
		{
			"download html", "attachment", `{"thread":88,"n":12}`, "",
			"GET /api/v3/threads/88/attachments/12", `<html>`, 502, false,
			"refusal http_502: HTTP 502",
			[]string{`GET /api/v3/threads/88/attachments/12`},
		},
		{
			"write unread hint", "write", `{"thread":88}`, "hello",
			"POST /api/v3/threads/88/messages", refusalUnread, 409, false,
			"refusal not_received: 2 unread <msg> → read (odea read 88 --new, then write again)",
			[]string{`POST /api/v3/threads/88/messages {"content":"hello"}`},
		},
		{
			"write goal review", "write", `{"thread":88}`, "hello",
			"POST /api/v3/threads/88/messages", refusalGoal, 409, false,
			"refusal goal_review_required: 10 reminders went by without a review of the goal of thread 88, last reviewed 2026-12-01: \"Ship the importer\". Nothing is recorded. → Change it with `odea goal 88 \"<stable deliverable or scope>\"`, or confirm it still holds with `odea goal 88 --confirm`, then send again.",
			[]string{`POST /api/v3/threads/88/messages {"content":"hello"}`},
		},
		{
			"write fallback", "write", `{"thread":88}`, "hello",
			"POST /api/v3/threads/88/messages", refusalFallback, 422, false,
			"refusal 42.0: numeric <error> → handle",
			[]string{`POST /api/v3/threads/88/messages {"content":"hello"}`},
		},
		{
			"write html", "write", `{"thread":88}`, "hello",
			"POST /api/v3/threads/88/messages", `<html>`, 502, false,
			"refusal http_502: HTTP 502",
			[]string{`POST /api/v3/threads/88/messages {"content":"hello"}`},
		},
	} {
		odea := newWitness(t)
		odea.plan = map[string][]plannedReply{testCase.route: {{testCase.status, testCase.reply}}}
		odea.status = 599
		output := odea.run(testCase.command, testCase.args, testCase.body, testCase.json)
		if output != testCase.want {
			t.Errorf("%s: output\n got %q\nwant %q", testCase.name, output, testCase.want)
		}
		if !slices.Equal(odea.log, testCase.sent) {
			t.Errorf("%s: requests\n got %q\nwant %q", testCase.name, odea.log, testCase.sent)
		}
	}
}
