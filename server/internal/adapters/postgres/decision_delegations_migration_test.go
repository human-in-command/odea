package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestDecisionDelegationsMigration000130(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000130_")); err != nil {
		t.Fatalf("migrate pre-000130: %v", err)
	}
	var userID, machineID, agentID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'tool-a', 'worker', 'demo') RETURNING id`, machineID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000130: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000130_decision_delegations.sql")
	if err != nil {
		t.Fatalf("read 000130: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000130: %v", err)
	}

	grantedAt := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	expiresAt := grantedAt.Add(7 * 24 * time.Hour)
	var delegationID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO decision_delegations (owner_user_id, agent_id, kind, expires_at, granted_by, granted_at)
		VALUES ($1, $2, 'accept_free_tool', $3, $1, $4)
		RETURNING id
	`, userID, agentID, expiresAt, grantedAt).Scan(&delegationID); err != nil {
		t.Fatalf("insert valid delegation: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO decision_delegation_machines (delegation_id, machine_id)
		VALUES ($1, $2)
	`, delegationID, machineID); err != nil {
		t.Fatalf("insert delegation machine: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO decision_delegations (owner_user_id, agent_id, kind, expires_at, granted_by, granted_at)
		VALUES ($1, $2, 'accept_paid_tool', $3, $1, $4)
	`, userID, agentID, expiresAt, grantedAt); err == nil {
		t.Error("invalid decision_delegations.kind was accepted")
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO decision_delegations (owner_user_id, agent_id, kind, expires_at, granted_by, granted_at)
		VALUES ($1, $2, 'accept_free_tool', $3, $1, $3)
	`, userID, agentID, grantedAt); err == nil {
		t.Error("expires_at <= granted_at was accepted")
	}
	if _, err := pool.Exec(ctx, `
		UPDATE decision_delegations SET withdrawn_at = $2 WHERE id = $1
	`, delegationID, grantedAt.Add(time.Hour)); err == nil {
		t.Error("withdrawn_at without withdrawn_by was accepted")
	}
	if _, err := pool.Exec(ctx, `
		UPDATE decision_delegations SET withdrawn_at = $2, withdrawn_by = $3 WHERE id = $1
	`, delegationID, grantedAt.Add(time.Hour), userID); err != nil {
		t.Fatalf("withdraw delegation: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("second migrate run: %v", err)
	}
}
