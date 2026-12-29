package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestParentOutageEpisodeMigration000125(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000125_")); err != nil {
		t.Fatalf("migrate pre-000125: %v", err)
	}

	var userID, machineID, agentID, sessID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('outage-owner', 'Outage Owner', 'outage-owner@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator)
		VALUES ($1, 'outage-box', 'machine', TRUE)
		RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'outage-agent', 'claude-code', 'example/repo')
		RETURNING id
	`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode)
		VALUES ($1, 'out01', 'claude-code', 'push')
		RETURNING id
	`, agentID).Scan(&sessID); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000125: %v", err)
	}

	var episode *string
	if err := pool.QueryRow(ctx, `SELECT parent_outage_episode FROM sessions WHERE id = $1`, sessID).Scan(&episode); err != nil {
		t.Fatalf("read parent_outage_episode: %v", err)
	}
	if episode != nil {
		t.Fatalf("parent_outage_episode = %q, want NULL", *episode)
	}

	if _, err := pool.Exec(ctx, `UPDATE sessions SET parent_outage_episode = 'exhausted:2026-12-29T18:00:00Z' WHERE id = $1`, sessID); err != nil {
		t.Fatalf("update parent_outage_episode: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("re-run migrate 000125: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT parent_outage_episode FROM sessions WHERE id = $1`, sessID).Scan(&episode); err != nil {
		t.Fatalf("re-read parent_outage_episode: %v", err)
	}
	if episode == nil || *episode != "exhausted:2026-12-29T18:00:00Z" {
		t.Fatalf("parent_outage_episode after rerun = %v, want preserved", episode)
	}
}
