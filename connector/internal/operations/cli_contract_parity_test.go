package operations

import (
	"encoding/json"
	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"strings"
	"testing"

	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func TestCLIContractOperationsParsing(t *testing.T) {
	t.Run("thread pending invitations with and without expiry", func(t *testing.T) {
		detail := v3fake.ThreadDetail(42, "Contract check", apiv3.ThreadStateOpen)
		detail.Me = apiv3.ThreadCaller{Participant: true}
		detail.PendingInvitations = []apiv3.PendingInvite{
			{Agent: "worker@host-a", ExpiresAt: strptr("2026-12-07T15:30:00Z")},
			{TargetAgentName: "partner-bot"},
		}
		g, _ := fakeOperations(detail, nil)
		out, err := g.thread(A{"thread": grammar.Int64(42)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "Pending invitations: worker@host-a (until ") {
			t.Fatalf("missing timed pending invitation: %s", out.Text)
		}
		if !strings.Contains(out.Text, ", partner-bot") {
			t.Fatalf("missing approval pending invitation without expiry: %s", out.Text)
		}
	})

	t.Run("invite pending approval flag", func(t *testing.T) {
		g, _ := fakeOperations(v3fake.InvitePending("partner-bot"), nil)
		out, err := g.invite(A{"thread": grammar.Int64(42), "addresses": grammar.StrList("partner-bot")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "invitation waiting for its next session") {
			t.Fatalf("unexpected invite output: %s", out.Text)
		}
	})

	t.Run("invite already in thread", func(t *testing.T) {
		g, _ := fakeOperations(v3fake.InviteAdded(false, "partner-bot"), nil)
		out, err := g.invite(A{"thread": grammar.Int64(42), "addresses": grammar.StrList("partner-bot")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "ok partner-bot is already in thread 42") {
			t.Fatalf("expected already-in-thread output: %s", out.Text)
		}
		if strings.Contains(out.Text, "joins thread") {
			t.Fatalf("already-present invite must not read as a new join: %s", out.Text)
		}
	})

	t.Run("invite newly added", func(t *testing.T) {
		g, _ := fakeOperations(v3fake.InviteAdded(true, "partner-bot"), nil)
		out, err := g.invite(A{"thread": grammar.Int64(42), "addresses": grammar.StrList("partner-bot")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "ok partner-bot joins thread 42") {
			t.Fatalf("expected joins output for a new participant: %s", out.Text)
		}
	})

	t.Run("invite pending offline invitation is not already-in-thread", func(t *testing.T) {
		g, _ := fakeOperations(v3fake.Unserved(pyjson.O(
			"added", false,
			"pending_invitation", true,
			"participant", pyjson.O("name", "partner-bot"),
		), "added"), nil)
		out, err := g.invite(A{"thread": grammar.Int64(42), "addresses": grammar.StrList("partner-bot")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "ok partner-bot joins thread 42 — invitation waiting for its next session") {
			t.Fatalf("expected pending-invitation output: %s", out.Text)
		}
		if strings.Contains(out.Text, "already in thread") {
			t.Fatalf("pending invitation must not read as already in thread: %s", out.Text)
		}
	})

	t.Run("spawn auto tool from top-level and english parameters", func(t *testing.T) {
		spawn := v3fake.Spawn(88)
		spawn.Tool = "codex"
		spawn.Action = apiv3.Action{ID: 88, State: apiv3.ActionStateRequested, Parameters: json.RawMessage(`{"tool": "codex"}`)}
		g, _ := fakeOperations(spawn, nil)
		out, err := g.launch(A{"thread": grammar.Int64(42), "machine": grammar.Str("host-a"), "role": grammar.Str("Worker"), "repo": grammar.Str("demo")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "codex on host-a") {
			t.Fatalf("expected resolved tool codex, got: %s", out.Text)
		}
	})

	t.Run("spawn states the level fallback", func(t *testing.T) {
		spawn := v3fake.Spawn(89)
		spawn.Tool = "claude-code"
		spawn.LevelFallback = &apiv3.LevelFallbackDetail{Line: "Level expert requested, advanced obtained: x (subscription saturated)."}
		g, _ := fakeOperations(spawn, nil)
		out, err := g.launch(A{"thread": grammar.Int64(42), "machine": grammar.Str("host-a"), "role": grammar.Str("Worker"), "repo": grammar.Str("demo"), "level": grammar.Str("expert")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "\nLevel expert requested, advanced obtained: x (subscription saturated).\n") {
			t.Fatalf("missing level fallback: %s", out.Text)
		}
	})

	t.Run("pulse delivery_blocked object and query filters", func(t *testing.T) {
		// The pulse stays a literal: it tells its items from its trees by the
		// presence of the "trees" key, which a typed reply always carries.
		g, seen := fakeOperations(pyjson.O(
			"items", []any{
				pyjson.O(
					"handle", "worker@host-a",
					"sessions", []any{
						pyjson.O(
							"session_id", int64(5),
							"code", "abc12",
							"state", "listening",
							"delivery_blocked", pyjson.O("reason", "guard active", "since", "2026-12-07T14:00:00Z"),
						),
					},
				),
			},
		), nil)
		out, err := g.pulse(A{"machine": grammar.Str("host-a"), "agent": grammar.Str("worker")}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.Text, "delivery blocked: guard active") {
			t.Fatalf("missing delivery blocked reason: %s", out.Text)
		}
		if len(*seen) != 1 || !strings.Contains((*seen)[0].path, "machine=host-a") || !strings.Contains((*seen)[0].path, "agent=worker") {
			t.Fatalf("expected machine and agent query filters, got %+v", *seen)
		}
	})
}
