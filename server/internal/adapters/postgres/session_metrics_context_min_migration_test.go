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
)

func TestSessionMetricsContextMinMigration000097(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000097_")); err != nil {
		t.Fatalf("migrate pre-000097: %v", err)
	}

	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	var userID, machineID, agentID, predID, succID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('ctxminuser', 'Ctx Min', 'ctxmin@example.test', TRUE, $1) RETURNING id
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
		VALUES ($1, 'worker-ctxmin', 'claude-code', 'perso/odea') RETURNING id
	`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode)
		VALUES ($1, 'pred1', 'claude-code', 'push') RETURNING id
	`, agentID).Scan(&predID); err != nil {
		t.Fatalf("seed pred session: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode)
		VALUES ($1, 'succ1', 'claude-code', 'push') RETURNING id
	`, agentID).Scan(&succID); err != nil {
		t.Fatalf("seed succ session: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO session_metrics (session_id, context_used, context_max, nature, metric_state, measured_at)
		VALUES ($1, 88768, 200000, 'fill', 'ok', $2)
	`, predID, now); err != nil {
		t.Fatalf("seed pre-migration session_metrics: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000097: %v", err)
	}

	var preMin *int
	if err := pool.QueryRow(ctx, `SELECT context_used_min FROM session_metrics WHERE session_id = $1`, predID).Scan(&preMin); err != nil {
		t.Fatalf("query pre-migration row: %v", err)
	}
	if preMin != nil {
		t.Fatalf("pre-migration context_used_min = %v, want nil", *preMin)
	}

	repo := postgres.NewOrchestrationRepo(pool)
	intVal := func(v int) *int { return &v }
	if err := repo.UpsertSessionMetricsBatch(ctx, []domain.SessionMetricRecord{
		{SessionID: succID, ContextUsed: intVal(25000), ContextMax: intVal(200000), Nature: "fill", MetricState: "ok", MeasuredAt: &now},
	}); err != nil {
		t.Fatalf("upsert light metric: %v", err)
	}
	later := now.Add(5 * time.Minute)
	if err := repo.UpsertSessionMetricsBatch(ctx, []domain.SessionMetricRecord{
		{SessionID: succID, ContextUsed: intVal(165000), ContextMax: intVal(200000), Nature: "fill", MetricState: "ok", MeasuredAt: &later},
	}); err != nil {
		t.Fatalf("upsert filled metric: %v", err)
	}
	// Cumulative/failed readings must not overwrite context_used_min.
	if err := repo.UpsertSessionMetrics(ctx, domain.SessionMetricRecord{
		SessionID: succID, ContextUsed: intVal(1000), Nature: "cumulative", MetricState: "ok", MeasuredAt: &later,
	}); err != nil {
		t.Fatalf("upsert cumulative metric: %v", err)
	}
	if err := repo.UpsertSessionMetrics(ctx, domain.SessionMetricRecord{
		SessionID: succID, ContextUsed: intVal(0), Nature: "fill", MetricState: "failed", MeasuredAt: &later,
	}); err != nil {
		t.Fatalf("upsert failed metric: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, handoff_note, successor_session_id, done_at)
		VALUES ($1, $2, 'done', 'operator', 'owner', 'note', $3, $4)
	`, predID, agentID, succID, now); err != nil {
		t.Fatalf("seed done handoff: %v", err)
	}

	ret, err := repo.GetSuccessorRecentReturn(ctx, succID)
	if err != nil {
		t.Fatalf("GetSuccessorRecentReturn: %v", err)
	}
	if ret.MinContextUsed == nil || *ret.MinContextUsed != 25000 {
		t.Fatalf("GetSuccessorRecentReturn.MinContextUsed = %v, want 25000", ret.MinContextUsed)
	}

	if _, err := pool.Exec(ctx, `UPDATE session_metrics SET context_used_min = -1 WHERE session_id = $1`, succID); err == nil {
		t.Fatal("expected CHECK violation for negative context_used_min")
	}

	body, err := fs.ReadFile(migrations.FS, "000097_session_metrics_context_min.sql")
	if err != nil {
		t.Fatalf("read 000097: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000097 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000097: %v", err)
	}
}
