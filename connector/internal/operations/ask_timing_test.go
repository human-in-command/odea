package operations

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

func TestQuestionSendsUrgencyAndExpiry(t *testing.T) {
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
	args := A{"thread": grammar.Int64(35), "to": grammar.StrList("ana@odea"), "urgency": grammar.Str("blocking"), "expires_in": grammar.Str("5m")}
	body := posted(args)
	for _, want := range []string{`"urgency":"blocking"`, `"expires_in":"5m"`} {
		if !strings.Contains(body, want) {
			t.Errorf("posted body lacks %s: %s", want, body)
		}
	}
	if body := posted(A{"thread": grammar.Int64(35), "to": grammar.StrList("ana@odea")}); strings.Contains(body, "urgency") || strings.Contains(body, "expires_in") {
		t.Errorf("without the options nothing is sent: %s", body)
	}
}
