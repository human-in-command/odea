package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestMaxLevelApprovalEffortMigration000163(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000163_")); err != nil {
		t.Fatalf("migrate pre-000163: %v", err)
	}
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	var userID, threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('alice', 'Alice', 'alice@example.test', TRUE, $1) RETURNING id
	`, now).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, owner_user_id, state, scope, created_at, last_activity_at)
		VALUES ('Approvals', $1, 'open', 'personal', $2, $2) RETURNING id
	`, userID, now).Scan(&threadID); err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	var messages [2]int64
	for i := range messages {
		if err := pool.QueryRow(ctx, `
			INSERT INTO messages (thread_id, owner_user_id, kind, content, created_at)
			VALUES ($1, $2, 'message', 'max please', $3) RETURNING id
		`, threadID, userID, now).Scan(&messages[i]); err != nil {
			t.Fatalf("seed message: %v", err)
		}
	}
	spend := `INSERT INTO max_level_approvals (message_id, purpose, consumed_at) VALUES ($1, $2, $3)`
	if _, err := pool.Exec(ctx, spend, messages[0], "spawn", now); err != nil {
		t.Fatalf("seed spent approval: %v", err)
	}

	for range 2 {
		if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
			t.Fatalf("migrate 000163: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, spend, messages[1], "effort", now); err != nil {
		t.Fatalf("an effort change spends an approval: %v", err)
	}
}
