package operations

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestLeaveConfirmFlag(t *testing.T) {
	t.Run("without --confirm omits confirm", func(t *testing.T) {
		g, reqs := responses(v3fake.JSON(apiv3.LeaveThreadResponse{
			ThreadID: 35,
			Removed:  "dev@m#c1",
		}))
		out, err := g.leave(A{"thread": grammar.Int64(35), "reason": grammar.Str("done"), "confirm": grammar.Bool(false)}, nil)
		if err != nil || out.Code != grammar.OK {
			t.Fatalf("leave = (%+v, %v)", out, err)
		}
		rawBody, err := json.Marshal((*reqs)[0].body)
		if err != nil {
			t.Fatalf("encode body: %v", err)
		}
		var sent map[string]any
		if err := json.Unmarshal(rawBody, &sent); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if _, hasConfirm := sent["confirm"]; hasConfirm {
			t.Fatalf("expected confirm omitted when false, got %v", sent)
		}
	})

	t.Run("with --confirm sends confirm=true and reports closed requests", func(t *testing.T) {
		g, reqs := responses(v3fake.JSON(apiv3.LeaveThreadResponse{
			ThreadID:       35,
			Removed:        "dev@m#c1",
			ClosedRequests: []int64{101, 102},
		}))
		out, err := g.leave(A{"thread": grammar.Int64(35), "reason": grammar.Str("done"), "confirm": grammar.Bool(true)}, nil)
		if err != nil || out.Code != grammar.OK {
			t.Fatalf("leave --confirm = (%+v, %v)", out, err)
		}
		rawBody, err := json.Marshal((*reqs)[0].body)
		if err != nil {
			t.Fatalf("encode body: %v", err)
		}
		var sent leaveThreadRequest
		if err := json.Unmarshal(rawBody, &sent); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if !sent.Confirm || sent.Reason != "done" {
			t.Fatalf("sent = %+v, want Confirm=true Reason=done", sent)
		}
		if !strings.Contains(out.Text, "closed 2 open request(s) without answer") {
			t.Fatalf("output = %q, want closed requests note", out.Text)
		}
	})
}
