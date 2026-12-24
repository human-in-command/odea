package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
)

// `odea show-request` shows a human's written answer in full: a long answer
// whose end says the opposite of its start must reach the agent whole, not
// clipped after the first wording (GH #2118).
func TestRequestedShowsHumanAnswerInFull(t *testing.T) {
	fixedSearchClock(t)
	longAnswer := strings.Repeat("At first sight option A looks right. ", 13) +
		"After sleeping on it, finally choose option B instead."
	g, _ := fakeOperations(searchReply(t, `{
		"id": 71,
		"thread": {"id": 88, "subject": "Choice"},
		"author": null,
		"created_at": "2026-12-22T10:00:00Z",
		"content": "which option?",
		"request": {"open": 0, "recipients": [], "statuses": [], "text": "choose"},
		"answer": {
			"answered_at": "2026-12-22T11:00:00Z",
			"answered_by": null,
			"body": "`+longAnswer+`",
			"options": []
		}
	}`), nil)
	out, err := g.requested(A{"message": grammar.Int64(71)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "finally choose option B instead.") {
		t.Errorf("answer clipped, tail missing from output:\n%s", out.Text)
	}
}
