package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

// TestListGatewayMessagesReadsFileDocumentAndReplyTarget checks the references a
// guest message is built from: every live file of its own thread in the order
// it was sent, and a reply target only when it is live, in the thread and after
// the guest's entry.
func TestListGatewayMessagesReadsFileDocumentAndReplyTarget(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	seedID := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}

	userID := seedID(`INSERT INTO users (login, display_name, email, state) VALUES ('gw-owner', 'Gw Owner', 'gw@example.test', 'active') RETURNING id`)
	machID := seedID(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('gw-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
	agentID := seedID(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'gw-agent', 'claude-code', 'repo-gw', $2, $2) RETURNING id`, machID, now)
	newThread := func(subject string) int64 {
		return seedID(`INSERT INTO threads (subject, created_by, scope, owner_user_id, created_at, last_activity_at)
			VALUES ($1, $2, 'personal', $3, $4, $4) RETURNING id`, subject, agentID, userID, now)
	}
	threadID, otherThread := newThread("Guest thread"), newThread("Other thread")
	docID := seedID(`INSERT INTO documents (thread_id, title, content, created_by, created_at)
		VALUES ($1, 'Plan', 'body', $2, $3) RETURNING id`, threadID, agentID, now)

	message := func(thread int64, replyTo, viewingDoc *int64) int64 {
		return seedID(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, reply_to, viewing_doc, created_at)
			VALUES ($1, $2, 'message', $3, 'text', $4, $5, $6) RETURNING id`, thread, userID, agentID, replyTo, viewingDoc, now)
	}
	file := func(thread, messageID int64, name string, position int, archived bool) {
		var archivedAt *time.Time
		if archived {
			archivedAt = &now
		}
		id := seedID(`INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, created_by, created_at, archived_at)
			VALUES ($1, $2, 'text/plain', 1, $3, $4, $5, $6, $7) RETURNING id`,
			thread, name, strings.Repeat("a", 64), "key-"+name, agentID, now, archivedAt)
		if _, err := pool.Exec(ctx, `INSERT INTO message_files (message_id, attachment_id, position) VALUES ($1, $2, $3)`, messageID, id, position); err != nil {
			t.Fatalf("link file %s: %v", name, err)
		}
	}

	before := message(threadID, nil, nil)
	entry := message(threadID, nil, nil)
	target := message(threadID, nil, nil)
	gone := message(threadID, nil, nil)
	if _, err := pool.Exec(ctx, `UPDATE messages SET deleted_at = $1, deleted_reason = 'test' WHERE id = $2`, now, gone); err != nil {
		t.Fatalf("delete message: %v", err)
	}
	foreign := message(otherThread, nil, nil)

	full := message(threadID, &target, &docID)
	file(threadID, full, "archived.txt", 1, true)
	file(otherThread, full, "foreign.txt", 2, false)
	file(threadID, full, "shown.txt", 3, false)
	file(threadID, full, "second.txt", 4, false)
	hidden := []int64{message(threadID, &before, nil), message(threadID, &gone, nil), message(threadID, &foreign, nil)}

	rows, err := postgres.NewContentRepo(pool).ListGatewayMessages(ctx, threadID, &entry, 0, 50)
	if err != nil {
		t.Fatalf("list gateway messages: %v", err)
	}
	seen := map[int64]int{}
	for i, row := range rows {
		seen[row.Message.ID] = i
	}
	got := rows[seen[full]]
	if got.AuthorAgentID != agentID {
		t.Fatalf("author = %d, want %d", got.AuthorAgentID, agentID)
	}
	var names []string
	for _, f := range got.Attachments {
		names = append(names, f.Name)
	}
	if len(names) != 2 || names[0] != "shown.txt" || names[1] != "second.txt" {
		t.Fatalf("files = %q, want shown.txt then second.txt, archived and foreign excluded", names)
	}
	if got.ViewingDoc == nil || *got.ViewingDoc != docID {
		t.Fatalf("viewing doc = %v, want %d", got.ViewingDoc, docID)
	}
	if got.ReplyTarget == nil || got.ReplyTarget.ID != target || got.ReplyTarget.Kind != "message" {
		t.Fatalf("reply target = %+v, want message %d", got.ReplyTarget, target)
	}
	for _, id := range hidden {
		if reply := rows[seen[id]].ReplyTarget; reply != nil {
			t.Errorf("message %d carries reply target %d, want none", id, reply.ID)
		}
	}
}
