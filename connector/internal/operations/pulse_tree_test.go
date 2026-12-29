package operations

import (
	"odea/connector/internal/grammar"
	"reflect"
	"strings"
	"testing"

	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
)

func TestPulseTreeFormattingAndFlags(t *testing.T) {
	t.Run("renders per-person indented tree with standby, launcher, thread and goal", func(t *testing.T) {
		var gotPath string
		payload := pyjson.O(
			"trees", []any{
				pyjson.O(
					"owner_user_id", int64(1),
					"person", "Hugo",
					"roots", []any{
						pyjson.O(
							"session_id", int64(10),
							"code", "phmzy",
							"handle", "chef@sentinel",
							"role", "Chef de chantier",
							"state", "listening",
							"launcher", "hugo@odea",
							"launcher_human", true,
							"launch_thread", pyjson.O(
								"thread_id", int64(5060),
								"subject", "Chantier Odea",
								"goal", "Pilotage des lots",
							),
							"children", []any{
								pyjson.O(
									"session_id", int64(11),
									"code", "stby1",
									"handle", "dev@sentinel",
									"role", "Reviewer",
									"state", "hibernated",
									"hibernated", true,
									"launch_thread", pyjson.O(
										"thread_id", int64(5318),
										"subject", "Dev #1276",
									),
								),
							},
						),
					},
				),
				pyjson.O(
					"owner_user_id", int64(2),
					"person", "Alice",
					"roots", []any{
						pyjson.O(
							"session_id", int64(20),
							"code", "",
							"handle", "Alice · Codex",
							"state", "busy",
						),
					},
				),
			},
		)
		g := NewOnes(func(method, path string, body any) (any, error) {
			gotPath = path
			return payload, nil
		}, &local.Identification{SessionID: 1}, nil)
		g.raw = rawOf(g.call)

		out, err := g.pulse(A{"project": grammar.Str("odea"), "all": grammar.Bool(true)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(gotPath, "project=odea") || !strings.Contains(gotPath, "all=true") {
			t.Fatalf("expected project and all query params, got path=%q", gotPath)
		}
		want := strings.Join([]string{
			"Hugo",
			`  chef@sentinel#phmzy "Chef de chantier" · listening · launched by hugo@odea · thread 5060 "Chantier Odea" — goal: Pilotage des lots`,
			`    dev@sentinel#stby1 "Reviewer" · standby (wakes on a human message, or one that asks it something) · thread 5318 "Dev #1276"`,
			"Alice",
			"  Alice · Codex · busy",
		}, "\n")
		if out.Text != want {
			t.Errorf("pulse tree output:\ngot:\n%s\n\nwant:\n%s", out.Text, want)
		}
		if want := asBody(out.Raw); !reflect.DeepEqual(want, asBody(payload)) {
			t.Errorf("expected raw payload to be preserved for --json")
		}
	})

	t.Run("empty trees returns nobody", func(t *testing.T) {
		g := NewOnes(func(method, path string, body any) (any, error) {
			return v3fake.PulseTrees(), nil
		}, &local.Identification{SessionID: 1}, nil)
		g.raw = rawOf(g.call)
		out, err := g.pulse(A{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if out.Text != "nobody" {
			t.Fatalf("got %q, want %q", out.Text, "nobody")
		}
	})

	t.Run("single-project scope reports project name, hidden count, and --all command", func(t *testing.T) {
		payload := pyjson.O(
			"scope", "default",
			"scope_project", "Odea",
			"hidden_listening_sessions", 2,
			"trees", []any{
				pyjson.O(
					"owner_user_id", int64(1),
					"person", "Louis",
					"roots", []any{
						pyjson.O(
							"session_id", int64(10),
							"code", "od01",
							"handle", "dev@box",
							"state", "listening",
						),
					},
				),
			},
		)
		g := NewOnes(func(method, path string, body any) (any, error) {
			return payload, nil
		}, &local.Identification{SessionID: 1}, nil)
		g.raw = rawOf(g.call)
		out, err := g.pulse(A{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Join([]string{
			"Louis",
			"  dev@box#od01 · listening",
			"Showing project Odea only (2 listening sessions in other projects hidden — run odea pulse --all)",
		}, "\n")
		if out.Text != want {
			t.Errorf("got:\n%s\n\nwant:\n%s", out.Text, want)
		}
		if want := asBody(out.Raw); !reflect.DeepEqual(want, asBody(payload)) {
			t.Errorf("expected raw payload preserved for --json")
		}
	})

	t.Run("single-project scope with zero hidden sessions and empty tree", func(t *testing.T) {
		payload := pyjson.O(
			"scope", "default",
			"scope_project", "Odea",
			"hidden_listening_sessions", 0,
			"trees", []any{},
		)
		g := NewOnes(func(method, path string, body any) (any, error) {
			return payload, nil
		}, &local.Identification{SessionID: 1}, nil)
		g.raw = rawOf(g.call)
		out, err := g.pulse(A{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := "nobody\nShowing project Odea only (0 listening sessions in other projects hidden — run odea pulse --all)"
		if out.Text != want {
			t.Errorf("got:\n%s\n\nwant:\n%s", out.Text, want)
		}
	})
}
