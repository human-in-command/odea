package operations

import (
	"odea/connector/internal/grammar"
	"strings"
	"testing"

	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestPulseShowsQuadrupletWhenMetadataPresent(t *testing.T) {
	// Literal on purpose: the pulse reads the presence of its `trees` key, which
	// a typed PulseResponse always writes (as null).
	payload := pyjson.O("items", []any{
		pyjson.O(
			"handle", "worker-opencode@workstation",
			"machine", "workstation",
			"agent_type", "opencode",
			"sessions", []any{
				pyjson.O(
					"session_id", int64(77),
					"code", "abc12",
					"role", "Builder",
					"state", "listening",
					"account_label", "Local Gateway",
					"provider", "local",
					"model", "local/qwen-35b",
				),
			},
		),
	})
	g := NewOnes(func(method, path string, body any) (any, error) {
		return payload, nil
	}, &local.Identification{SessionID: 1}, nil)
	g.raw = rawOf(g.call)

	out, err := g.pulse(A{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `worker-opencode@workstation#abc12 "Builder" · listening · workstation · opencode · Local Gateway · local/qwen-35b`
	if out.Text != want {
		t.Errorf("pulse quadruplet output:\ngot:\n%s\nwant:\n%s", out.Text, want)
	}
}

func TestSpawnShowsResolvedAccountAndModelWhenPresent(t *testing.T) {
	label := "Local Gateway"
	g, _ := fakeOperations(v3fake.JSON(apiv3.LaunchResult{ID: 91, State: apiv3.ActionState("pending"), Tool: "opencode",
		Model: "local/qwen-35b", AccountLabel: &label, Action: apiv3.Action{ID: 91, State: apiv3.ActionState("pending")}}), nil)
	out, err := g.launch(A{
		"thread":  grammar.Int64(42),
		"machine": grammar.Str("workstation"),
		"tool":    grammar.Str("opencode"),
		"role":    grammar.Str("Builder"),
		"repo":    grammar.Str("demo")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, `opencode on workstation (Local Gateway · local/qwen-35b), role "Builder"`) {
		t.Fatalf("expected quadruplet in spawn output, got: %s", out.Text)
	}
}
