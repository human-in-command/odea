package operations

import (
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

func TestClosingAThreadShowsWhatStillWaitsElsewhere(t *testing.T) {
	waiting := []any{}
	ops := testOps(t, func(method, path string, _ any) (any, error) {
		if method != "POST" || path != "/api/v3/threads/88/close" {
			t.Fatalf("unexpected call: %s %s", method, path)
		}
		return pyjson.O("id", 88, "subject", "Invoice", "state", "closed", "reminders", waiting), nil
	})
	for _, want := range []string{"ok thread \"Invoice\" (#88) closed", "ok thread \"Invoice\" (#88) closed\nreminder open_requests: request #15 in thread 4 still waits for you"} {
		out, err := ops.shut(A{"thread": grammar.Str("88"), "conclusion": grammar.Str("done")}, nil)
		if err != nil || out.Text != want {
			t.Errorf("close gives %q, %v, want %q", out.Text, err, want)
		}
		waiting = []any{pyjson.O("rule", "open_requests", "line", "request #15 in thread 4 still waits for you")}
	}
}
