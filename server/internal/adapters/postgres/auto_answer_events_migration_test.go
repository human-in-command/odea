package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestAutoAnswerEventsMigration000084 upgrades a database holding a message with
// an event: it keeps it, both answer events are accepted, an unknown one is
// still refused, and re-running the migration keeps the data.
func TestAutoAnswerEventsMigration000084(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000084_")); err != nil {
		t.Fatalf("migrate pre-000084: %v", err)
	}
	seed := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	userID := seed(`INSERT INTO users (login, display_name, email) VALUES ('event-owner', 'Event Owner', 'event-owner@example.test') RETURNING id`)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	threadID := seed(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('events', $1, 'personal', $2) RETURNING id`, agentID, userID)
	old := seed(`INSERT INTO messages (thread_id, owner_user_id, kind, content, event) VALUES ($1, $2, 'system', 'closed', 'question_reminder') RETURNING id`, threadID, userID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000084: %v", err)
	}
	insert := `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, event) VALUES ($1, $2, 'message', $3, 'x', $4)`
	for _, event := range []string{"answer_automatic", "answer_corrected"} {
		if _, err := pool.Exec(ctx, insert, threadID, userID, agentID, event); err != nil {
			t.Fatalf("%s must be accepted: %v", event, err)
		}
	}
	if _, err := pool.Exec(ctx, insert, threadID, userID, agentID, "unknown"); err == nil {
		t.Fatal("an unknown event must still be refused")
	}
	body, err := fs.ReadFile(migrations.FS, "000084_auto_answer_events.sql")
	if err != nil {
		t.Fatalf("read 000084: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000084: %v", err)
	}
	var event string
	if err := pool.QueryRow(ctx, `SELECT event FROM messages WHERE id = $1`, old).Scan(&event); err != nil || event != "question_reminder" {
		t.Fatalf("old event = %q, %v", event, err)
	}
}
