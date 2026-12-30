package operations

import (
	"errors"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

func TestAcceptToolRequestAndOutput(t *testing.T) {
	var bodies []wireBody
	ops := testOps(t, func(method, path string, body any) (any, error) {
		if method != "POST" || path != "/api/v3/machines/tools/accept" {
			t.Fatalf("unexpected call: %s %s", method, path)
		}
		var sent wireBody
		decodeRawJSON(rawBytesOf(body), &sent)
		bodies = append(bodies, sent)
		return pyjson.O("machine", "box", "tool", "tool-a", "decided_by", "alice-agent@box#ab12"), nil
	})

	out, err := ops.acceptTool(A{"tool": grammar.Str("tool-a"), "machine": grammar.Str("box")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bodies[0]["tool"] != "tool-a" || bodies[0]["machine"] != "box" {
		t.Fatalf("unexpected body: %+v", bodies[0])
	}
	if out.Text != "ok tool tool-a accepted on box by alice-agent@box#ab12" {
		t.Fatalf("unexpected output: %q", out.Text)
	}

	if _, err := ops.acceptTool(A{"tool": grammar.Str("tool-a")}, nil); err != nil {
		t.Fatal(err)
	}
	if _, hasMachine := bodies[1]["machine"]; hasMachine {
		t.Fatalf("the machine must be omitted when unset: %+v", bodies[1])
	}
}

func TestAcceptToolReturnsTheRefusal(t *testing.T) {
	refused := errors.New("delegation_required")
	ops := testOps(t, func(string, string, any) (any, error) { return nil, refused })

	if _, err := ops.acceptTool(A{"tool": grammar.Str("tool-a")}, nil); !errors.Is(err, refused) {
		t.Fatalf("expected the refusal, got %v", err)
	}
}
