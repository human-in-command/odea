package operations

import (
	"reflect"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
)

func TestPulseScheduledWakeupsFormatting(t *testing.T) {
	t.Run("renders Wake-ups section with recurring, paused, and no-summary entries and preserves raw JSON", func(t *testing.T) {
		var gotPath string
		payload := pyjson.O(
			"trees", []any{
				pyjson.O(
					"owner_user_id", int64(1),
					"person", "Alice",
					"roots", []any{
						pyjson.O(
							"session_id", int64(10),
							"code", "od01",
							"handle", "dev@workstation",
							"state", "listening",
						),
					},
				),
			},
			"scheduled_wakeups", []any{
				pyjson.O(
					"thread_id", int64(12),
					"thread_subject", "Build watch",
					"number", 1,
					"summary", "Check CI status",
					"next_fire_at", "2026-12-29T15:30:00Z",
					"next_label", "15:30",
					"recurrence", "every 15 min, from 14:00 to 18:00 (at most 17 occurrences)",
					"set_by", "agent@workstation",
					"paused", false,
				),
				pyjson.O(
					"thread_id", int64(14),
					"thread_subject", "Team watch",
					"number", 2,
					"next_fire_at", "2026-12-30T09:00:00Z",
					"next_label", "30/12 09:00",
					"set_by", "Bob · Claude",
					"paused", true,
				),
			},
		)
		ops := NewOnes(func(method, path string, body any) (any, error) {
			gotPath = path
			return payload, nil
		}, &local.Identification{SessionID: 1}, nil)
		ops.raw = rawOf(ops.call)

		out, err := ops.pulse(A{"thread": grammar.Int64(12)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(gotPath, "thread=12") {
			t.Fatalf("expected thread=12 in query, got %q", gotPath)
		}
		want := strings.Join([]string{
			"Alice",
			"  dev@workstation#od01 · listening",
			"",
			"Wake-ups",
			`  thread 12 "Build watch" · #1 · next 15:30 · every 15 min, from 14:00 to 18:00 (at most 17 occurrences) · set by agent@workstation : Check CI status`,
			`  thread 14 "Team watch" · #2 · paused · next 30/12 09:00 · set by Bob · Claude`,
		}, "\n")
		if out.Text != want {
			t.Errorf("pulse output:\ngot:\n%s\n\nwant:\n%s", out.Text, want)
		}
		if want := asBody(out.Raw); !reflect.DeepEqual(want, asBody(payload)) {
			t.Errorf("expected raw payload to be preserved for --json")
		}
	})

	t.Run("omits Wake-ups section when no scheduled wakeups are active", func(t *testing.T) {
		payload := pyjson.O("trees", []any{})
		ops := NewOnes(func(method, path string, body any) (any, error) {
			return payload, nil
		}, &local.Identification{SessionID: 1}, nil)
		ops.raw = rawOf(ops.call)
		out, err := ops.pulse(A{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if out.Text != "nobody" {
			t.Fatalf("got %q, want %q", out.Text, "nobody")
		}
	})
}
