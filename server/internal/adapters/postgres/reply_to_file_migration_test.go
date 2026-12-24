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
		), th AS (
			INSERT INTO threads (subject, scope, owner_user_id, state)
			SELECT 'Before', 'personal', id, 'open' FROM u RETURNING id, owner_user_id
		), parent AS (
			INSERT INTO messages (thread_id, owner_user_id, kind, content)
			SELECT id, owner_user_id, 'message', 'first' FROM th RETURNING id, thread_id, owner_user_id
		)
		INSERT INTO messages (thread_id, owner_user_id, kind, content, reply_to)
		SELECT thread_id, owner_user_id, 'message', 'second', id FROM parent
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
