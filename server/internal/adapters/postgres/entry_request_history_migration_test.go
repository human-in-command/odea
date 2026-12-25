package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestEntryRequestHistoryMigration000096(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000096_")); err != nil {
		t.Fatalf("migrate pre-000096: %v", err)
	}
	var userID, machineID, creatorAgent, reqAgent, sessApproved, sessEndedApproved, sessLeftOpen, sessExpired, sessPending, threadID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	endedAt := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	admittedAt := endedAt.Add(-15 * time.Minute)
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	seed(&creatorAgent, `INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'owner', 'aucun', $2) RETURNING id`, machineID, userID)
	seed(&reqAgent, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'req', 'demo') RETURNING id`, machineID)
	seed(&sessApproved, `INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 's1111', 'claude-code', 'push') RETURNING id`, reqAgent)
	seed(&sessEndedApproved, `INSERT INTO sessions (agent_id, code, adapter, wake_mode, ended_at, end_reason) VALUES ($1, 's4444', 'claude-code', 'push', $2, 'detached') RETURNING id`, reqAgent, endedAt)
	seed(&sessLeftOpen, `INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 's5555', 'claude-code', 'push') RETURNING id`, reqAgent)
	seed(&sessExpired, `INSERT INTO sessions (agent_id, code, adapter, wake_mode, ended_at, end_reason) VALUES ($1, 's2222', 'claude-code', 'push', $2, 'expired') RETURNING id`, reqAgent, endedAt)
	seed(&sessPending, `INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 's3333', 'claude-code', 'push') RETURNING id`, reqAgent)
	seed(&threadID, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Entry', $1, $2, 'personal') RETURNING id`, userID, creatorAgent)

	var idApproved, idEndedApproved, idLeftOpen, idExpired, idPending int64
	seed(&idApproved, `INSERT INTO entry_requests (thread_id, agent_id, session_id, reason) VALUES ($1, $2, $3, 'join') RETURNING id`, threadID, reqAgent, sessApproved)
	if _, err := pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, threadID, reqAgent, sessApproved); err != nil {
		t.Fatalf("seed participant: %v", err)
	}
	seed(&idEndedApproved, `INSERT INTO entry_requests (thread_id, agent_id, session_id, reason, resolved_at) VALUES ($1, $2, $3, 'join-then-ended', $4) RETURNING id`, threadID, reqAgent, sessEndedApproved, admittedAt)
	seed(&idLeftOpen, `INSERT INTO entry_requests (thread_id, agent_id, session_id, reason, resolved_at) VALUES ($1, $2, $3, 'join-left-still-open', $4) RETURNING id`, threadID, reqAgent, sessLeftOpen, admittedAt)
	seed(&idExpired, `INSERT INTO entry_requests (thread_id, agent_id, session_id, reason, resolved_at) VALUES ($1, $2, $3, 'ended', $4) RETURNING id`, threadID, reqAgent, sessExpired, endedAt)
	seed(&idPending, `INSERT INTO entry_requests (thread_id, agent_id, session_id, reason) VALUES ($1, $2, $3, 'waiting') RETURNING id`, threadID, reqAgent, sessPending)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000096: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000096_entry_request_history.sql")
	if err != nil {
		t.Fatalf("read 000096: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000096: %v", err)
	}

	readState := func(id int64) string {
		t.Helper()
		var st string
		if err := pool.QueryRow(ctx, `SELECT state FROM entry_requests WHERE id = $1`, id).Scan(&st); err != nil {
			t.Fatalf("read state %d: %v", id, err)
		}
		return st
	}
	if got := readState(idApproved); got != "approved" {
		t.Errorf("approved state = %q, want approved", got)
	}
	if got := readState(idEndedApproved); got != "approved" {
		t.Errorf("approved-then-ended state = %q, want approved", got)
	}
	if got := readState(idLeftOpen); got != "approved" {
		t.Errorf("approved-left-open state = %q, want approved", got)
	}
	if got := readState(idExpired); got != "expired" {
		t.Errorf("expired state = %q, want expired", got)
	}
	if got := readState(idPending); got != "pending" {
		t.Errorf("pending state = %q, want pending", got)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, added_by) VALUES ($1, $2, $3, 'member', $4)`, threadID, reqAgent, sessPending, creatorAgent); err != nil {
		t.Fatalf("admit pending participant: %v", err)
	}
	if got := readState(idPending); got != "approved" {
		t.Errorf("admitted pending state = %q, want approved", got)
	}
	var decidedBy int64
	if err := pool.QueryRow(ctx, `SELECT decided_by FROM entry_requests WHERE id = $1`, idPending).Scan(&decidedBy); err != nil || decidedBy != userID {
		t.Errorf("admitted pending decided_by = %d (%v), want %d", decidedBy, err, userID)
	}
}
