package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

func TestAgreementListsWhatWaitsWithTheCommandToCopy(t *testing.T) {
	ops := testOps(t, func(method, path string, _ any) (any, error) {
		if method != "GET" || path != "/api/v3/agreements" {
			t.Fatalf("unexpected call: %s %s", method, path)
		}
		waiting := pyjson.O("id", 12, "state", "pending", "act", "close thread 42", "why", "Only the lead closes it.",
			"asked_by", "writer@box#ab12", "asker_seat", "desk", "asker_reason", "finished", "thread_id", 42, "created_at", "2027-01-01T09:00:00Z")
		return pyjson.O("agreements", []any{waiting}), nil
	})
	out, err := ops.agreement(A{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"writer@box#ab12 (desk)", "wants to close thread 42", "(thread on invitation)", "odea agreement 12 <yes|no>", "Only the lead closes it.", "reason given: finished"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("%q misses %q", out.Text, want)
		}
	}
}

func TestAgreementAnswersOnceAndARefusalNeedsAReason(t *testing.T) {
	var bodies []wireBody
	state := "made"
	ops := testOps(t, func(method, path string, body any) (any, error) {
		if method != "POST" || path != "/api/v3/agreements/12/answer" {
			t.Fatalf("unexpected call: %s %s", method, path)
		}
		var sent wireBody
		decodeRawJSON(rawBytesOf(body), &sent)
		bodies = append(bodies, sent)
		return pyjson.O("id", 12, "state", state, "act", "close thread 42", "created_at", "2027-01-01T09:00:00Z"), nil
	})
	if _, err := ops.agreement(A{"agreement": grammar.Str("12")}, nil); err == nil {
		t.Error("an agreement without an answer was sent")
	}
	if _, err := ops.agreement(A{"agreement": grammar.Str("12"), "answer": grammar.Str("no")}, nil); err == nil || len(bodies) != 0 {
		t.Errorf("a refusal without a reason gives %v, %d sent", err, len(bodies))
	}
	out, err := ops.agreement(A{"agreement": grammar.Str("12"), "answer": grammar.Str("yes")}, nil)
	if err != nil || out.Text != "ok agreement 12 · done: close thread 42" {
		t.Errorf("a yes gives %q, %v", out.Text, err)
	}
	state = "refused"
	out, err = ops.agreement(A{"agreement": grammar.Str("12"), "answer": grammar.Str("no"), "reason": grammar.Str("still in use")}, nil)
	if err != nil || !strings.Contains(out.Text, "refused") || bodies[1]["reason"] != "still in use" || bodies[1]["answer"] != "no" {
		t.Errorf("a no gives %q, %v, sent %+v", out.Text, err, bodies)
	}
}
