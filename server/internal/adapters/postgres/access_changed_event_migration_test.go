package postgres_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestAccessChangedEventMigration000124(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000124_")); err != nil {
		t.Fatalf("migrate pre-000124: %v", err)
	}

	var userID, machineID, agentID, threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, state)
		VALUES ('ac-owner', 'AC Owner', 'ac-owner@example.test', 'active')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator)
		VALUES ($1, 'ac-box', 'machine', FALSE)
		RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'ac-author', 'claude', 'example/repo')
		RETURNING id
	`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, owner_user_id, created_by, scope)
		VALUES ('AccessChanged migration test', $1, $2, 'personal')
		RETURNING id
	`, userID, agentID).Scan(&threadID); err != nil {
		t.Fatalf("seed thread: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, content, event)
		VALUES ($1, $2, 'system', 'Thread access changed from free to invitation.', 'access_changed')
	`, threadID, userID); err == nil {
		t.Fatal("pre-000124 accepted access_changed in messages.event")
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000124: %v", err)
	}

	body, err := fs.ReadFile(migrations.FS, "000124_access_changed_event.sql")
	if err != nil {
		t.Fatalf("read 000124: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000124 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000124 SQL: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, content, event, event_data)
		VALUES ($1, $2, 'system', 'Thread access changed from free to invitation.', $3, '{"actor":{"kind":"human","name":"alice@odea"},"from":"free","to":"invitation"}'::jsonb)
	`, threadID, userID, string(domain.MessageEventAccessChanged)); err != nil {
		t.Fatalf("insert access_changed after 000124: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, content, event)
		VALUES ($1, $2, 'system', 'Thread opened.', 'opened')
	`, threadID, userID); err != nil {
		t.Fatalf("insert existing event after 000124: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, content, event)
		VALUES ($1, $2, 'system', 'Bad.', 'bogus_event')
	`, threadID, userID); err == nil {
		t.Fatal("bogus_event accepted by messages_event_check after 000124")
	}
}
