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
	  "reason": "Relance le lot 4.", "state": "pending", "created_at": "%s"}, "created": %t}`, askHumanCreatedAt, created)
	v, err := pyjson.Load([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTerminateAskHumanSendsTrimmedReason(t *testing.T) {
	var method, path string
	var body *pyjson.Object
	calls := 0
	g := &Operations{raw: rawOf(v3fake.Call(t, func(m, c string, x any) (any, error) {
		method, path, body = m, c, asBody(x)
		calls++
		return recordedRequest(t, true), nil
	}))}
	s, err := g.finish(A{"session": grammar.Str("a role é"), "ask_human": grammar.Str("  Relance le lot 4.  ")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if method != "POST" || path != "/api/v3/sessions/a%20role%20%C3%A9/termination-requests" {
		t.Fatalf("appel = %s %s", method, path)
	}
	if body.Get("reason") != "Relance le lot 4." {
		t.Fatalf("corps %s", pyjson.Dumps(body, -1))
	}
	if want := "ok request to end session a role é sent to its owner (request 7, pending): the owner answers in Odea"; s.Text != want {
		t.Fatalf("texte :\n%s\nveut :\n%s", s.Text, want)
	}
	if calls != 1 {
		t.Fatalf("%d appels", calls)
	}
}

func TestTerminateAskHumanShowsPendingRequestWithItsDate(t *testing.T) {
	g := &Operations{raw: rawOf(v3fake.Call(t, func(m, c string, x any) (any, error) {
		return recordedRequest(t, false), nil
	}))}
	s, err := g.finish(A{"session": grammar.Str("42"), "ask_human": grammar.Str("Relance")}, nil)
	if err != nil {
		t.Fatalf("une demande déjà en attente ne doit pas être une erreur : %v", err)
	}
	created, _ := time.Parse(time.RFC3339, askHumanCreatedAt)
	want := "request to end session 42 already pending since " + created.In(Paris).Format("2006-01-02 15:04") +
		" (request 7): Relance le lot 4. — the owner has not answered yet"
	if s.Text != want {
		t.Fatalf("texte :\n%s\nveut :\n%s", s.Text, want)
	}
}

func TestTerminateAskHumanRefusesBeforeAnyCall(t *testing.T) {
	calls := 0
	g := &Operations{raw: rawOf(v3fake.Call(t, func(m, c string, x any) (any, error) {
		calls++
		return recordedRequest(t, true), nil
	}))}
	for name, a := range map[string]A{
		"raison vide":       {"session": grammar.Str("42"), "ask_human": grammar.Str("")},
		"raison blanche":    {"session": grammar.Str("42"), "ask_human": grammar.Str(" \t\n ")},
		"sans session":      {"ask_human": grammar.Str("Relance")},
		"avec --action":     {"action": grammar.Int64(3), "ask_human": grammar.Str("Relance")},
		"session et action": {"session": grammar.Str("42"), "action": grammar.Int64(3), "ask_human": grammar.Str("Relance")},
	} {
		if _, err := g.finish(a, nil); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	if calls != 0 {
		t.Errorf("%d appel(s) malgré le refus", calls)
	}
}

func TestTerminateAskHumanGrammarWiring(t *testing.T) {
	gr, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	g := &Operations{raw: rawOf(v3fake.Call(t, func(m, c string, x any) (any, error) {
		calls++
		return recordedRequest(t, true), nil
	}))}
	if _, err := gr.Parse([]string{"terminate", "42", "--ask-human"}); err == nil {
		t.Error("--ask-human sans valeur : accepté")
	}
	for _, argv := range [][]string{
		{"terminate", "42", "--ask-human", ""},
		{"terminate", "42", "--ask-human", "   "},
	} {
		r, err := gr.Parse(argv)
		if err != nil {
			t.Fatalf("%q : %v", argv, err)
		}
		if _, err := g.finish(A(r.Args), nil); err == nil {
			t.Errorf("%q : accepté", argv)
		}
	}
	if calls != 0 {
		t.Fatalf("%d appel(s) malgré le refus", calls)
	}
	r, err := gr.Parse([]string{"terminate", "42", "--ask-human", "Relance"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.finish(A(r.Args), nil); err != nil || calls != 1 {
		t.Fatalf("appel : %v (%d)", err, calls)
	}
}
