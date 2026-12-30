package operations

import (
	"fmt"
	"testing"
	"time"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
)

const askHumanCreatedAt = "2026-12-30T16:50:00Z"

func recordedRequest(t *testing.T, created bool) any {
	t.Helper()
	body := fmt.Sprintf(`{"request": {"id": 7, "target_session_id": 42, "requester_session_id": 37,
	  "reason": "Please end lot 4.", "state": "pending", "created_at": "%s"}, "created": %t}`, askHumanCreatedAt, created)
	reply, err := pyjson.Load([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

func TestTerminateAskHumanSendsTrimmedReason(t *testing.T) {
	var method, path string
	var sent *pyjson.Object
	calls := 0
	ops := &Operations{raw: rawOf(v3fake.Call(t, func(verb, route string, body any) (any, error) {
		method, path, sent = verb, route, asBody(body)
		calls++
		return recordedRequest(t, true), nil
	}))}
	out, err := ops.finish(A{"session": grammar.Str("a role café"), "ask_human": grammar.Str("  Please end lot 4.  ")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if method != "POST" || path != "/api/v3/sessions/a%20role%20caf%C3%A9/termination-requests" {
		t.Fatalf("call = %s %s", method, path)
	}
	if sent.Get("reason") != "Please end lot 4." {
		t.Fatalf("body %s", pyjson.Dumps(sent, -1))
	}
	if want := "ok request to end session a role café sent to its owner (request 7, pending): the owner answers in Odea"; out.Text != want {
		t.Fatalf("text:\n%s\nwant:\n%s", out.Text, want)
	}
	if calls != 1 {
		t.Fatalf("%d calls", calls)
	}
}

func TestTerminateAskHumanShowsPendingRequestWithItsDate(t *testing.T) {
	ops := &Operations{raw: rawOf(v3fake.Call(t, func(string, string, any) (any, error) {
		return recordedRequest(t, false), nil
	}))}
	out, err := ops.finish(A{"session": grammar.Str("42"), "ask_human": grammar.Str("Please end it")}, nil)
	if err != nil {
		t.Fatalf("a request already pending must not be an error: %v", err)
	}
	created, _ := time.Parse(time.RFC3339, askHumanCreatedAt)
	want := "request to end session 42 already pending since " + created.In(Paris).Format("2006-01-02 15:04") +
		" (request 7): Please end lot 4. — the owner has not answered yet"
	if out.Text != want {
		t.Fatalf("text:\n%s\nwant:\n%s", out.Text, want)
	}
}

func TestTerminateAskHumanRefusesBeforeAnyCall(t *testing.T) {
	calls := 0
	ops := &Operations{raw: rawOf(v3fake.Call(t, func(string, string, any) (any, error) {
		calls++
		return recordedRequest(t, true), nil
	}))}
	for name, args := range map[string]A{
		"empty reason":       {"session": grammar.Str("42"), "ask_human": grammar.Str("")},
		"blank reason":       {"session": grammar.Str("42"), "ask_human": grammar.Str(" \t\n ")},
		"no session":         {"ask_human": grammar.Str("Please end it")},
		"with --action":      {"action": grammar.Int64(3), "ask_human": grammar.Str("Please end it")},
		"session and action": {"session": grammar.Str("42"), "action": grammar.Int64(3), "ask_human": grammar.Str("Please end it")},
	} {
		if _, err := ops.finish(args, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if calls != 0 {
		t.Errorf("%d call(s) despite the refusal", calls)
	}
}

func TestTerminateAskHumanGrammarWiring(t *testing.T) {
	grammarTable, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	ops := &Operations{raw: rawOf(v3fake.Call(t, func(string, string, any) (any, error) {
		calls++
		return recordedRequest(t, true), nil
	}))}
	if _, err := grammarTable.Parse([]string{"terminate", "42", "--ask-human"}); err == nil {
		t.Error("--ask-human without value: accepted")
	}
	for _, argv := range [][]string{
		{"terminate", "42", "--ask-human", ""},
		{"terminate", "42", "--ask-human", "   "},
	} {
		parsed, err := grammarTable.Parse(argv)
		if err != nil {
			t.Fatalf("%q: %v", argv, err)
		}
		if _, err := ops.finish(A(parsed.Args), nil); err == nil {
			t.Errorf("%q: accepted", argv)
		}
	}
	if calls != 0 {
		t.Fatalf("%d call(s) despite the refusal", calls)
	}
	parsed, err := grammarTable.Parse([]string{"terminate", "42", "--ask-human", "Please end it"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.finish(A(parsed.Args), nil); err != nil || calls != 1 {
		t.Fatalf("call: %v (%d)", err, calls)
	}
}
