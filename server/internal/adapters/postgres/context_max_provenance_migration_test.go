package postgres_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestContextMaxProvenanceMigration000075(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000075_")); err != nil {
		t.Fatalf("migrate pre-000075: %v", err)
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var userID, machineID, agentID, sessionID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('ctxuser', 'Ctx User', 'ctx@example.test', TRUE, $1) RETURNING id
	`, now).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface, created_at)
		VALUES ($1, 'devbox', 'machine', FALSE, FALSE, $2) RETURNING id
	`, userID, now).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'worker-ctx', 'claude-code', 'perso/agora') RETURNING id
	`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode)
		VALUES ($1, 'c1648', 'claude-code', 'push') RETURNING id
	`, agentID).Scan(&sessionID); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	// A pre-migration metric row keeps its values.
	used := 88_768
	if _, err := pool.Exec(ctx, `
		INSERT INTO session_metrics (session_id, context_used, context_max, nature, metric_state, measured_at)
		VALUES ($1, $2, 1_000_000, 'text', 'active', $3)
	`, sessionID, used, now); err != nil {
		t.Fatalf("seed session metric: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000075: %v", err)
	}

	// Existing row is intact and the provenance columns stayed NULL.
	var max int
	var src, rel *string
	if err := pool.QueryRow(ctx, `
		SELECT context_max, context_max_source, context_max_reliability
		FROM session_metrics WHERE session_id = $1
	`, sessionID).Scan(&max, &src, &rel); err != nil {
		t.Fatalf("query existing metric: %v", err)
	}
	if max != 1_000_000 || src != nil || rel != nil {
		t.Fatalf("existing row changed: max=%d src=%v rel=%v", max, src, rel)
	}

	// A catalog-filled provenance is accepted; unknown source or reliability is rejected.
	if _, err := pool.Exec(ctx, `
		UPDATE session_metrics SET context_max_source = 'catalogue', context_max_reliability = 'official'
		WHERE session_id = $1
	`, sessionID); err != nil {
		t.Fatalf("update provenance: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE session_metrics SET context_max_source = 'guessed' WHERE session_id = $1
	`, sessionID); err == nil {
		t.Fatal("expected CHECK violation for unknown context_max_source")
	}
	if _, err := pool.Exec(ctx, `
		UPDATE session_metrics SET context_max_reliability = 'approximate' WHERE session_id = $1
	`, sessionID); err == nil {
		t.Fatal("expected CHECK violation for unknown context_max_reliability")
	}

	// Idempotent rerun of 000075 SQL body (single-transaction safe).
	body, err := fs.ReadFile(migrations.FS, "000075_context_max_provenance.sql")
	if err != nil {
		t.Fatalf("read 000075: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000075 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000075: %v", err)
	}
}
