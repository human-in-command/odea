package operations

import (
	"encoding/json"
	"odea/connector/internal/grammar"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/pyjson"
)

func TestStrictIntegersRejectBoolStringAndFloat(t *testing.T) {
	raw := []byte(`{"id":42,"participants_count":true,"open_requests":"3","recommended":1.5,"decisions_total":0}`)
	var item struct {
		ID                jsonID  `json:"id"`
		ParticipantsCount jsonInt `json:"participants_count"`
		OpenRequests      jsonInt `json:"open_requests"`
		Recommended       jsonInt `json:"recommended"`
		DecisionsTotal    jsonInt `json:"decisions_total"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !item.ID.Set || item.ID.String() != "42" {
		t.Fatalf("ID = %+v, want 42", item.ID)
	}
	if item.ParticipantsCount.Set || item.OpenRequests.Set || item.Recommended.Set {
		t.Fatalf("bool/string/float coerced to int: %+v", item)
	}
	if !item.DecisionsTotal.Set || item.DecisionsTotal.Val != 0 {
		t.Fatalf("zero integer should be Set=true Val=0, got %+v", item.DecisionsTotal)
	}
	if _, ok := strictArgInt64(true); ok {
		t.Fatal("strictArgInt64 must reject bool")
	}
	if _, ok := strictArgInt64("42"); ok {
		t.Fatal("strictArgInt64 must reject string")
	}
	if _, ok := strictArgInt64(12.5); ok {
		t.Fatal("strictArgInt64 must reject non-integer float")
	}
	if n, ok := strictArgInt64(int64(7)); !ok || n != 7 {
		t.Fatalf("strictArgInt64(7) = %d, %v", n, ok)
	}
}

func TestTolerantDecodeReadAndListsSkipBadSiblingsAndNestedObjects(t *testing.T) {
	before := Now
	Now = func() time.Time { return time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC) }
	defer func() { Now = before }()

	payload, err := pyjson.Load([]byte(`{
		"items": [
			"bad-string-entry",
			123,
			null,
			{
				"id": 10,
				"kind": "message",
				"thread_id": 5,
				"created_at": "2026-10-31T10:00:00Z",
				"author": "not-an-object",
				"for": 99,
				"request": [],
				"files": ["bad-file", null, {"id": 3, "name": "ok.txt", "archived": false}],
				"options": ["opt A", 123, null, "opt B"],
				"recommended": true,
				"content": "hello"
			}
		],
		"has_more": "not-a-bool"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	g := testOps(t, func(method, path string, body any) (any, error) {
		return payload, nil
	})
	out, err := g.read(A{"thread": grammar.Int64(5)}, nil)
	if err != nil {
		t.Fatalf("read failed on malformed siblings/nested fields: %v", err)
	}
	if !strings.Contains(out.Text, "[#10 ") || !strings.Contains(out.Text, "Odea") {
		t.Fatalf("expected valid message #10 with fallback Odea author, got %q", out.Text)
	}
	if !strings.Contains(out.Text, `File "ok.txt" (#3)`) {
		t.Fatalf("expected valid file #3, got %q", out.Text)
	}
	if strings.Contains(out.Text, "(recommended)") {
		t.Fatalf("boolean recommended must not match option 1: %q", out.Text)
	}
}

func TestTolerantDecodeThreadAndGatewayAndRequests(t *testing.T) {
	payload, err := pyjson.Load([]byte(`{
		"id": 77,
		"subject": "Check",
		"state": "open",
		"created_by": 42,
		"mandate": "bad",
		"steps": ["bad", {"id": 1, "statut": "done", "texte": "ok"}],
		"participants": ["bad", {"handle": "a@b"}],
		"pending_invitations": [123, {"agent": "c@d"}],
		"decisions": [false, {"created_at": "2026-10-31T10:00:00Z", "text": "ship"}],
		"decisions_total": "bad",
		"me": "bad"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	g := testOps(t, func(method, path string, body any) (any, error) {
		return payload, nil
	})
	out, err := g.thread(A{"thread": grammar.Int64(77)}, nil)
	if err != nil {
		t.Fatalf("thread failed: %v", err)
	}
	if !strings.Contains(out.Text, "Participants (1): a@b") || !strings.Contains(out.Text, "Decisions (1, latest):") {
		t.Fatalf("unexpected thread output: %q", out.Text)
	}
}

func TestDecodeReplyFalsyAndNonObject(t *testing.T) {
	for _, falsy := range []any{nil, false, int64(0), "", []any{}} {
		_, raw, err := decodeReply[idResponse](falsy)
		if err != nil || raw == nil {
			t.Fatalf("falsy %#v: got raw=%#v err=%v", falsy, raw, err)
		}
	}
	if _, _, err := decodeReply[idResponse]("not-an-object"); err == nil {
		t.Fatal("expected OperationError for non-object string")
	}
}

func TestOutputJSONDoesNotEscapeHTML(t *testing.T) {
	out := Output{Raw: struct {
		Line string `json:"line"`
	}{Line: "a < b & c > d"}}
	got := out.Output(true)
	if !strings.Contains(got, "a < b & c > d") {
		t.Fatalf("expected unescaped HTML in JSON output, got %q", got)
	}
}
