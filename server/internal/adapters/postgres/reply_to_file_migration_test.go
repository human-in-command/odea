package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestReplyToFileMigration000091 upgrades a database holding a reply: its
// column is empty afterwards, and re-executing the SQL is harmless.
func TestReplyToFileMigration000091(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000091_")); err != nil {
		t.Fatalf("migrate pre-000091: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		WITH u AS (
			INSERT INTO users (login, display_name, email)
			VALUES ('reply-owner', 'Reply Owner', 'reply-owner@example.test') RETURNING id
		), mach AS (
			INSERT INTO machines (owner_user_id, name, kind)
			SELECT id, 'worker-box', 'machine' FROM u RETURNING id, owner_user_id
		), ag AS (
			INSERT INTO agents (machine_id, agent_type, name, repo)
			SELECT id, 'codex', 'worker', 'odea' FROM mach RETURNING id
		), th AS (
			INSERT INTO threads (subject, scope, owner_user_id, created_by, state)
			SELECT 'Before', 'personal', mach.owner_user_id, ag.id, 'open' FROM mach, ag
			RETURNING id, owner_user_id, created_by
		), parent AS (
			INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content)
			SELECT id, owner_user_id, 'message', created_by, 'first' FROM th
			RETURNING id, thread_id, owner_user_id, author_agent
		)
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, reply_to)
		SELECT thread_id, owner_user_id, 'message', author_agent, 'second', id FROM parent
	`); err != nil {
		t.Fatalf("seed a reply: %v", err)
	}

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate 000091: %v", err)
	}
	var replies, withFile int
	if err := pool.QueryRow(ctx, `SELECT COUNT(reply_to), COUNT(reply_to_attachment_id) FROM messages`).Scan(&replies, &withFile); err != nil {
		t.Fatalf("read messages: %v", err)
	}
	if replies != 1 || withFile != 0 {
		t.Fatalf("replies=%d with a file=%d, want 1 and 0", replies, withFile)
	}
	raw, err := fs.ReadFile(migrations.FS, "000091_reply_to_file.sql")
	if err != nil {
		t.Fatalf("read 000091 sql: %v", err)
	}
	if _, err := pool.Exec(ctx, string(raw)); err != nil {
		t.Fatalf("re-exec 000091 sql: %v", err)
	}
}
