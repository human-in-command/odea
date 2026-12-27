package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestHandoffAbandonCauseMigration000106(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000106_")); err != nil {
		t.Fatalf("migrate pre-000106: %v", err)
	}

	var userID, machineID, agentID, sessionID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('hac-owner', 'HAC Owner', 'hac-owner@example.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind, is_operator) VALUES ($1, 'hac-box', 'machine', TRUE) RETURNING id`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'hac-agent', 'claude-code', 'example/repo') RETURNING id`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode)
		VALUES ($1, 'hac01', 'claude', 'push') RETURNING id
	`, agentID).Scan(&sessionID); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	var oldID, activeID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, reason, requested_at, abandoned_at)
		VALUES ($1, $2, 'abandoned', 'agent', 'hac-requester', 'written before the cause', $3, $3)
		RETURNING id
	`, sessionID, agentID, now).Scan(&oldID); err != nil {
		t.Fatalf("seed abandoned handoff before 000106: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000106: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000106_handoff_abandon_cause.sql")
	if err != nil {
		t.Fatalf("read 000106: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000106: %v", err)
	}

	var old *string
	if err := pool.QueryRow(ctx, `SELECT abandon_cause FROM handoffs WHERE id = $1`, oldID).Scan(&old); err != nil {
		t.Fatalf("read old row cause: %v", err)
	}
	if old != nil {
		t.Fatalf("row abandoned before 000106 has cause %q, want NULL", *old)
	}

	for _, bad := range []string{"expired", "Note_Expired", "", "refused"} {
		if _, err := pool.Exec(ctx, `UPDATE handoffs SET abandon_cause = $2 WHERE id = $1`, oldID, bad); err == nil {
			t.Fatalf("abandon_cause %q accepted by CHECK constraint", bad)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE handoffs SET abandon_cause = 'note_expired' WHERE id = $1`, oldID); err != nil {
		t.Fatalf("valid abandon_cause refused: %v", err)
	}

	if err := pool.QueryRow(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, handoff_note, requester_kind, requester_handle, requested_at, due_at)
		VALUES ($1, $2, 'launch', 'relay note', 'agent', 'hac-requester', $3, $3)
		RETURNING id
	`, sessionID, agentID, now).Scan(&activeID); err != nil {
		t.Fatalf("seed active handoff: %v", err)
	}
	ok, err := postgres.NewOrchestrationRepo(pool).AbandonHandoff(ctx, activeID, domain.HandoffAbandonLaunchRefused, "refused by the connector", now)
	if err != nil || !ok {
		t.Fatalf("AbandonHandoff = %v, %v; want true, nil", ok, err)
	}
	var got string
	if err := pool.QueryRow(ctx, `SELECT abandon_cause FROM handoffs WHERE id = $1`, activeID).Scan(&got); err != nil {
		t.Fatalf("read written cause: %v", err)
	}
	if got != string(domain.HandoffAbandonLaunchRefused) {
		t.Fatalf("written cause = %q, want %q", got, domain.HandoffAbandonLaunchRefused)
	}
}
