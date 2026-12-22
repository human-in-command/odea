package operations

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

// postedAsk runs ask and returns the JSON body the connector posted.
func postedAsk(t *testing.T, a A) string {
	t.Helper()
	var posted []byte
	g := testOps(t, func(method, path string, body any) (any, error) {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		posted = b
		return pyjson.O("message", pyjson.O("id", int64(7))), nil
	})
	text := "The problem: a choice; what it changes: the card."
	if _, err := g.ask(a, &text); err != nil {
		t.Fatal(err)
	}
	return string(posted)
}

func TestAskSendsConfidenceAndStakesRaw(t *testing.T) {
	body := postedAsk(t, A{
		"thread":     grammar.Int64(35),
		"to":         grammar.Str("ana@odea"),
		"option":     grammar.StrList("A — impact", "B — impact"),
		"recommend":  grammar.Int64(1),
		"confidence": grammar.Str("96|3"),
		"stakes":     grammar.Str("none"),
	})
	for _, want := range []string{`"confidence":"96|3"`, `"stakes":"none"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("posted body lacks %s: %s", want, body)
		}
	}
}

func TestAskWithoutFlagsPostsNoConfidence(t *testing.T) {
	body := postedAsk(t, A{
		"thread": grammar.Int64(35),
		"to":     grammar.Str("ana@odea"),
		"option": grammar.StrList("A — impact", "B — impact"),
	})
	for _, absent := range []string{"confidence", "stakes"} {
		if strings.Contains(body, absent) {
			t.Fatalf("a card without flags posts %s: %s", absent, body)
		}
	}
}
