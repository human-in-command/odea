package operations

import (
	"encoding/json"
	"errors"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/cmdusage"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/v3fake"
)

func TestOutcomeSeparatesRefusalsFromErrors(t *testing.T) {
	for _, c := range []struct {
		name          string
		u             use
		code          int
		outcome, slug string
	}{
		{"served", use{}, grammar.OK, cmdusage.OK, ""},
		{"guardrail", use{err: api.DecodeRefusal(409, []byte(`{"error":"not_received"}`))}, grammar.REFUSAL, cmdusage.Refused, "not_received"},
		{"right", use{err: api.DecodeRefusal(403, []byte(`{"error":"access_denied"}`))}, grammar.REFUSAL, cmdusage.Refused, "access_denied"},
		{"not found", use{err: api.NewRefusal(404, nil)}, grammar.REFUSAL, cmdusage.Error, "http_404"},
		{"server", use{err: api.NewRefusal(500, nil)}, grammar.REFUSAL, cmdusage.Error, "http_500"},
		{"stale", use{err: &local.LocalRefusal{Code: "stale_version"}}, grammar.REFUSAL, cmdusage.Refused, "stale_version"},
		{"stranger", use{err: &local.LocalRefusal{Code: "unknown_session"}}, grammar.REFUSAL, cmdusage.Error, "unknown_session"},
		{"excluded", use{slug: "excluded_tool"}, grammar.REFUSAL, cmdusage.Refused, "excluded_tool"},
		{"broken", use{err: errors.New("boom")}, grammar.REFUSAL, cmdusage.Error, "connector_error"},
		{"usage", use{}, grammar.USAGE, cmdusage.Error, "usage"},
		{"half", use{}, grammar.REFUSAL, cmdusage.Error, "incomplete"},
	} {
		if o, s := c.u.outcome(c.code); o != c.outcome || s != c.slug {
			t.Errorf("%s: %s/%s, want %s/%s", c.name, o, s, c.outcome, c.slug)
		}
	}
}

func TestProjectsUsageTellsReadingFromEditing(t *testing.T) {
	for op, want := range map[string]string{
		"": "projects", "list": "projects", "a typed search": "projects",
		"show": "projects-show", "voir": "projects-show", "Show": "projects-show",
		"edit": "projects-edit", "describe": "projects-edit", "verify": "projects-edit",
	} {
		if got := projectsUsage(op); got != want {
			t.Errorf("%q: %s, want %s", op, got, want)
		}
	}
}

func TestHandleCountsCommandsAndNothingTyped(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var sent []cmdusage.Total
	sv := &Service{Machine: fakeMachine{}, Grammar: g,
		API: func(string, string, any, int64) (any, error) { return v3fake.SessionList(), nil },
		Usage: &cmdusage.Collector{Send: func(l []cmdusage.Total) error {
			sent = append(sent, l...)
			return nil
		}}}
	sv.APIRaw = rawAPI(sv.API)
	ask := func(command string, operation ...any) {
		args := commandArgs{}
		if len(operation) > 0 {
			args["operation"] = operation[0]
		}
		callHandle(t, sv, wireRequest{V: int64(g.Protocol), Command: command, Args: args}, 4242, true)
	}
	ask("ping")
	ask("help")
	ask("my secret word")
	ask("whoami")
	ask("projects", "show")
	sv.Usage.Flush()
	got := map[string]string{}
	for _, x := range sent {
		got[x.Command] = x.Outcome + "/" + x.Error
	}
	if len(got) != 3 || got["projects-show"] != "error/unknown_session" || got[cmdusage.Unknown] != "error/usage:unknown_command" || got["whoami"] != "error/unknown_session" {
		t.Fatalf("got %+v", got)
	}
}

func TestCountUnreadableRawJSON(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var sent []cmdusage.Total
	sv := &Service{
		Machine: fakeMachine{},
		Grammar: g,
		API:     func(string, string, any, int64) (any, error) { return v3fake.SessionList(), nil },
		Usage: &cmdusage.Collector{Send: func(l []cmdusage.Total) error {
			sent = append(sent, l...)
			return nil
		}},
	}
	sv.APIRaw = rawAPI(sv.API)
	rep, err := sv.CountUnreadable(json.RawMessage(`{"command":"unknown-cmd","hints":{"ODEA_SESSION_ID":"999"}}`), 0, false)
	if err != nil {
		t.Fatalf("CountUnreadable error: %v", err)
	}
	if string(rep) != `{"code":0,"output":"ok"}` {
		t.Fatalf("CountUnreadable = %s, want {\"code\":0,\"output\":\"ok\"}", string(rep))
	}
	sv.Usage.Flush()
	if len(sent) != 1 || sent[0].Command != cmdusage.Unknown || sent[0].Error != "usage" {
		t.Fatalf("recorded usage = %+v", sent)
	}
}

func TestCountUnreadableKeepsOnlyKnownReasons(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ signal, want string }{
		{`{"command":"read","reason":"unknown_option"}`, "usage:unknown_option"},
		{`{"command":"read","reason":"argument_missing","name":"thread"}`, "usage:argument_missing:thread"},
		{`{"command":"read","reason":"option_repeated","name":"session"}`, "usage:option_repeated:session"},
		{`{"command":"read","reason":"argument_missing","name":"my-secret"}`, "usage:argument_missing"},
		{`{"command":"read","reason":"my-secret","name":"thread"}`, "usage"},
		{`{"command":"read"}`, "usage"},
	} {
		var sent []cmdusage.Total
		sv := &Service{Machine: fakeMachine{}, Grammar: g,
			API: func(string, string, any, int64) (any, error) { return v3fake.SessionList(), nil },
			Usage: &cmdusage.Collector{Send: func(l []cmdusage.Total) error {
				sent = append(sent, l...)
				return nil
			}}}
		sv.APIRaw = rawAPI(sv.API)
		if _, err := sv.CountUnreadable(json.RawMessage(c.signal), 0, false); err != nil {
			t.Fatal(err)
		}
		sv.Usage.Flush()
		if len(sent) != 1 || sent[0].Error != c.want {
			t.Errorf("%s: recorded %+v, want %s", c.signal, sent, c.want)
		}
	}
}

func TestHandleCountsWhyACommandWasUnreadable(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var sent []cmdusage.Total
	sv := &Service{Machine: fakeMachine{}, Grammar: g,
		Usage: &cmdusage.Collector{Send: func(l []cmdusage.Total) error {
			sent = append(sent, l...)
			return nil
		}}}
	ask := func(command string, args commandArgs) {
		callHandle(t, sv, wireRequest{V: int64(g.Protocol), Command: command, Args: args}, 4242, true)
	}
	ask("read", commandArgs{})
	ask("write", commandArgs{"thread": 5})
	sv.Usage.Flush()
	got := map[string]string{}
	for _, x := range sent {
		got[x.Command] = x.Error
	}
	if got["read"] != "usage:argument_missing:thread" || got["write"] != "usage:text_missing" {
		t.Fatalf("got %+v", got)
	}
}
