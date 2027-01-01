package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestSessionToolVersionMigration000159(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000159_")); err != nil {
		t.Fatalf("migrate pre-000159: %v", err)
	}
	var agentID, installationID, oldSessionID int64
	if err := pool.QueryRow(ctx, `
		WITH owner AS (
			INSERT INTO users (login, display_name, email, platform_admin, created_at)
			VALUES ('alice_versions', 'Alice', 'alice-versions@example.test', TRUE, now()) RETURNING id
		), machine AS (
			INSERT INTO machines (owner_user_id, name, kind, created_at)
			SELECT id, 'versionbox', 'machine', now() FROM owner RETURNING id
		), installation AS (
			INSERT INTO installations (machine_id, tool, version, version_major)
			SELECT id, 'opencode', '1.19.6', '1' FROM machine RETURNING id
		), agent AS (
			INSERT INTO agents (machine_id, name, agent_type, repo, created_at)
			SELECT id, 'alice', 'opencode', 'odea', now() FROM machine RETURNING id
		), session AS (
			INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			SELECT id, 'vold1', 'opencode', 'poll', now(), now() FROM agent RETURNING id, agent_id
		)
		SELECT agent.id, installation.id, session.id FROM agent, installation, session
	`).Scan(&agentID, &installationID, &oldSessionID); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000159: %v", err)
	}

	sessions := postgres.NewSessionRepo(pool)
	if old, err := sessions.GetSessionByID(ctx, oldSessionID); err != nil || old.ToolVersionMajor != "" {
		t.Fatalf("older session: %q %v", old.ToolVersionMajor, err)
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	created, err := sessions.CreateSession(ctx, domain.Session{
		AgentID: agentID, Code: "vnew1", Adapter: "opencode", StartedAt: now, InstallationID: &installationID,
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if got, err := sessions.GetSessionByID(ctx, created.ID); err != nil || got.ToolVersionMajor != "1" {
		t.Fatalf("new session: %q %v", got.ToolVersionMajor, err)
	}
}
