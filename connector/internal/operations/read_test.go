package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
)

func TestMessageCommandRendersFullMessageWithContext(t *testing.T) {
	fixedSearchClock(t)
	longBody := strings.Repeat("Detailed context line. ", 15) + "Final conclusion at the tail."
	longAnswer := strings.Repeat("First thought A. ", 15) + "Final answer B."
	ops, _ := fakeOperations(searchReply(t, `{
		"id": 335624,
		"thread_id": 7381,
		"thread": {"id": 7381, "subject": "Dev #3084 — single message", "state": "open"},
		"kind": "request",
		"author": {"name": "alice", "handle": "alice@box", "agent_type": "claude-code", "session_code": "abcd1", "session_role": "Dev"},
		"created_at": "2026-12-22T10:00:00Z",
		"content": "`+longBody+`",
		"reply_to": 335600,
		"reply_to_defaulted": false,
		"files": [{"id": 91, "name": "spec.md", "content_type": "text/markdown", "size_bytes": 120, "archived": false}],
		"reactions": [
			{"emoji": "👍", "label": "thumbs_up", "count": 2, "actors": ["alice@box", "bob@box"], "who": [{"name": "alice@box", "me": false}, {"name": "bob@box", "me": true}], "mine": true}
		],
		"options": ["Option A", "Option B"],
		"recommended": 1,
		"confidences": [20, 80],
		"stakes": "none",
		"request": {
			"options": ["Option A", "Option B"],
			"recommended": 1,
			"recipients": [{"recipient": "bob@box", "state": "done", "line": "bob@box: done"}],
			"statuses": [{"recipient": "bob@box", "state": "done", "line": "bob@box: done"}]
		},
		"answer": {
			"answered_at": "2026-12-22T10:30:00Z",
			"answered_by": {"name": "human", "handle": "human@odea"},
			"body": "`+longAnswer+`",
			"options": [1]
		},
		"removal": {
			"removed_at": "2026-12-22T10:45:00Z",
			"reason": "superseded"
		}
	}`), nil)

	out, err := ops.message(A{"id": grammar.Int64(335624)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`thread 7381 "Dev #3084 — single message" (open)`,
		`[#335624 22/12 11:00] alice@box#abcd1 "Dev" · reply to #335600 · request`,
		"Final conclusion at the tail.",
		`File "spec.md" (#91) — to read it: odea file 7381 91`,
		"reactions: 👍 2 (alice@box, bob@box)",
		"2. Option B (recommended) · confidence 80",
		"stakes: none",
		"  → bob@box: done",
		"answer from human@odea 22/12 11:30: 1 — ",
		"Final answer B.",
		"withdrawn 22/12 11:45: superseded",
	} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("missing %q in output:\n%s", want, out.Text)
		}
	}
}

func TestMessageCommandRendersEachAnswerStateAndHiddenNotice(t *testing.T) {
	fixedSearchClock(t)
	ops, _ := fakeOperations(searchReply(t, `{
		"id": 42,
		"thread_id": 7,
		"thread": {"id": 7, "subject": "Hidden thread", "state": "closed"},
		"kind": "message",
		"author": {"name": "alice", "handle": "alice@box"},
		"created_at": "2026-12-22T10:00:00Z",
		"content": "",
		"hidden": true,
		"deleted": false,
		"files": [],
		"reactions": []
	}`), nil)

	out, err := ops.message(A{"id": grammar.Int64(42)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, `thread 7 "Hidden thread" (closed)`) || !strings.Contains(out.Text, "(hidden)") {
		t.Fatalf("unexpected output for hidden message:\n%s", out.Text)
	}
}
