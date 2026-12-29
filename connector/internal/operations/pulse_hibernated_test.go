package operations

import (
	"testing"

	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
)

func TestPulseHibernatedLabel(t *testing.T) {
	// Literal on purpose: the pulse reads the presence of its `trees` key, which
	// a typed PulseResponse always writes (as null).
	payload := pyjson.O("items", []any{
		pyjson.O("handle", "project-gemini@host", "sessions", []any{
			pyjson.O(
				"session_id", int64(4201),
				"code", "stby1",
				"role", "Product Owner",
				"state", "hibernated",
				"hibernated", true,
			),
		}),
	})
	g := NewOnes(func(method, path string, body any) (any, error) {
		return payload, nil
	}, &local.Identification{SessionID: 1}, nil)
	g.raw = rawOf(g.call)

	out, err := g.pulse(A{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `project-gemini@host#stby1 "Product Owner" · standby (wakes on a human message, or one that asks it something)`
	if out.Text != want {
		t.Errorf("pulse hibernated output:\ngot:\n%s\nwant:\n%s", out.Text, want)
	}
}
