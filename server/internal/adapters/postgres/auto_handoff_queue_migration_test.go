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

func TestAutoHandoffQueueMigration000098(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000098_")); err != nil {
		t.Fatalf("migrate pre-000098: %v", err)
	}

	now := time.Date(2026, 12, 26, 11, 0, 0, 0, time.UTC)
	var userID, machineID, agentID, sess1, sess2, sess3 int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('ahquser', 'AHQ User', 'ahq@example.test', TRUE, $1) RETURNING id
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
		VALUES ($1, 'worker-ahq', 'claude-code', 'perso/odea') RETURNING id
	`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	for code, dst := range map[string]*int64{"ahq01": &sess1, "ahq02": &sess2, "ahq03": &sess3} {
		if err := pool.QueryRow(ctx, `
			INSERT INTO sessions (agent_id, code, adapter, wake_mode)
			VALUES ($1, $2, 'claude-code', 'push') RETURNING id
		`, agentID, code).Scan(dst); err != nil {
			t.Fatalf("seed session %s: %v", code, err)
		}
	}

	autoAt := now.Add(-30 * time.Second)
	if _, err := pool.Exec(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, handoff_note, requested_at, done_at, trigger_kind)
		VALUES ($1, $2, 'done', 'operator', 'owner', $3, 'note', $4, $4, 'auto')
	`, sess1, agentID, userID, autoAt); err != nil {
		t.Fatalf("seed pre-migration auto handoff: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000098: %v", err)
	}

	repo := postgres.NewOrchestrationRepo(pool)

	lastAt, err := repo.GetOwnerLastAutoHandoffAt(ctx, userID)
	if err != nil {
		t.Fatalf("GetOwnerLastAutoHandoffAt: %v", err)
	}
	if lastAt == nil || !lastAt.Equal(autoAt) {
		t.Fatalf("GetOwnerLastAutoHandoffAt = %v, want %v", lastAt, autoAt)
	}

	inserted, err := repo.EnqueueAutoHandoff(ctx, sess2, userID, now)
	if err != nil || !inserted {
		t.Fatalf("EnqueueAutoHandoff(sess2) = (%v, %v), want (true, nil)", inserted, err)
	}
	inserted, err = repo.EnqueueAutoHandoff(ctx, sess3, userID, now)
	if err != nil || !inserted {
		t.Fatalf("EnqueueAutoHandoff(sess3) = (%v, %v), want (true, nil)", inserted, err)
	}
	inserted, err = repo.EnqueueAutoHandoff(ctx, sess2, userID, now.Add(time.Minute))
	if err != nil || inserted {
		t.Fatalf("duplicate EnqueueAutoHandoff(sess2) = (%v, %v), want (false, nil)", inserted, err)
	}

	entries, err := repo.ListAutoHandoffQueueByOwner(ctx, userID)
	if err != nil {
		t.Fatalf("ListAutoHandoffQueueByOwner: %v", err)
	}
	if len(entries) != 2 || entries[0].SessionID != sess2 || entries[1].SessionID != sess3 {
		t.Fatalf("queue order = %+v, want [%d, %d]", entries, sess2, sess3)
	}

	if err := repo.DequeueAutoHandoff(ctx, sess2); err != nil {
		t.Fatalf("DequeueAutoHandoff(sess2): %v", err)
	}
	all, err := repo.ListAutoHandoffQueue(ctx)
	if err != nil {
		t.Fatalf("ListAutoHandoffQueue: %v", err)
	}
	if len(all) != 1 || all[0].SessionID != sess3 {
		t.Fatalf("ListAutoHandoffQueue = %+v, want [%d]", all, sess3)
	}

	body, err := fs.ReadFile(migrations.FS, "000098_auto_handoff_queue.sql")
	if err != nil {
		t.Fatalf("read 000098: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000098 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000098: %v", err)
	}
}
