package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
)

func TestPulseActivityFormatting(t *testing.T) {
	t.Run("formats activity on tree node when present", func(t *testing.T) {
		payload := pyjson.O(
			"trees", []any{
				pyjson.O(
					"owner_user_id", int64(1),
					"person", "Alice",
					"roots", []any{
						pyjson.O(
							"session_id", int64(10),
							"code", "act01",
							"handle", "worker@box",
							"state", "listening",
							"activity", pyjson.O(
								"open_threads", 2,
								"active_open_threads", 1,
								"interlocutors", 3,
								"messages_sent", 4,
								"messages_received", 5,
								"window_s", 3600,
								"window_messages_sent", 2,
								"window_messages_received", 3,
								"messages_per_hour", 5.0,
							),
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
		want := "Alice\n  worker@box#act01 · listening · 2 threads, 3 peers, 4 sent/5 recv (5.0/h)"
		if out.Text != want {
			t.Fatalf("got:\n%s\nwant:\n%s", out.Text, want)
		}
	})

	t.Run("formats singular units and omits rate when zero on items view", func(t *testing.T) {
		payload := pyjson.O(
			"items", []any{
				pyjson.O(
					"handle", "worker@box",
					"name", "worker",
					"machine", "box",
					"agent_type", "gemini",
					"sessions", []any{
						pyjson.O(
							"session_id", int64(10),
							"code", "act01",
							"state", "listening",
							"activity", pyjson.O(
								"open_threads", 1,
								"active_open_threads", 1,
								"interlocutors", 1,
								"messages_sent", 1,
								"messages_received", 0,
								"window_s", 3600,
								"window_messages_sent", 0,
								"window_messages_received", 0,
								"messages_per_hour", 0.0,
							),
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
		if !strings.Contains(out.Text, "1 thread, 1 peer, 1 sent/0 recv") {
			t.Fatalf("unexpected text: %q", out.Text)
		}
		if strings.Contains(out.Text, "/h)") {
			t.Fatalf("expected zero rate to be omitted, got: %q", out.Text)
		}
	})
}
