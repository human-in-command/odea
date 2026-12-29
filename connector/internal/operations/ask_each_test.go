package operations

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

func TestQuestionAsksEachPerson(t *testing.T) {
	posted := func(args A) string {
		t.Helper()
		var body string
		ops := testOps(t, func(method, path string, sent any) (any, error) {
			raw, err := json.Marshal(sent)
			if err != nil {
				t.Fatal(err)
			}
			body = string(raw)
			return pyjson.O("message", pyjson.O("id", int64(7))), nil
		})
		text := "The problem: a choice; what it changes: the card."
		if _, err := ops.question(args, &text); err != nil {
			t.Fatal(err)
		}
		return body
	}
	args := A{"thread": grammar.Int64(35), "to": grammar.StrList("ana@odea", "bob@odea"), "each": grammar.Bool(true)}
	body := posted(args)
	for _, want := range []string{`"recipients":["ana@odea","bob@odea"]`, `"answer_mode":"each"`} {
		if !strings.Contains(body, want) {
			t.Errorf("posted body lacks %s: %s", want, body)
		}
	}
	delete(args, "each")
	if body := posted(args); strings.Contains(body, "answer_mode") {
		t.Errorf("without --each nothing changes: %s", body)
	}
}

func TestShowRequestListsEachAnswer(t *testing.T) {
	ops := testOps(t, func(method, path string, body any) (any, error) {
		return pyjson.O(
			"id", int64(71), "content", "Do you both agree?", "created_at", "2026-12-03T12:00:00Z",
			"answer_mode", "each",
			"answer_state", pyjson.O("mode", "each", "answered_count", int64(1), "expected_count", int64(2),
				"answers", []any{pyjson.O("handle", "@ana@odea", "answered_at", "2026-12-03T12:05:00Z", "result", "Yes")},
				"missing", []any{pyjson.O("handle", "@bob@odea")},
				"left", []any{pyjson.O("handle", "@cy@odea")},
				"closed", []any{pyjson.O("handle", "@di@odea"), pyjson.O("name", "Eli")}),
		), nil
	})
	out, err := ops.requested(A{"message": grammar.Int64(71)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"answer mode: each person answers", "answers: 1/2 (waiting for @bob@odea)", "answer from @ana@odea", "Yes", "left without answering: @cy@odea", "closed without answering: @di@odea, Eli"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("missing %q in\n%s", want, out.Text)
		}
	}
}
