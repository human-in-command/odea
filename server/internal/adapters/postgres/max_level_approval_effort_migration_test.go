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
	var userID, machineID, agentID, threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('alice', 'Alice', 'alice@example.test', TRUE, $1) RETURNING id
	`, now).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'laptop', 'machine') RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, agent_type, name, repo, user_id)
		VALUES ($1, 'human', 'alice', '', $2) RETURNING id
	`, machineID, userID).Scan(&agentID); err != nil {
		t.Fatalf("seed human agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, owner_user_id, state, scope, created_at, last_activity_at)
		VALUES ('Approvals', $1, $2, 'open', 'personal', $3, $3) RETURNING id
	`, agentID, userID, now).Scan(&threadID); err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	var messages [2]int64
	for i := range messages {
		if err := pool.QueryRow(ctx, `
			INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
			VALUES ($1, $2, 'message', $3, 'max please', $4) RETURNING id
		`, threadID, userID, agentID, now).Scan(&messages[i]); err != nil {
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
