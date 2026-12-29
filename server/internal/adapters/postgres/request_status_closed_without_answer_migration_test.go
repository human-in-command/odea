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
	"odea/server/internal/testpg"
)

func TestRequestStatusClosedWithoutAnswerMigration000123(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000123_")); err != nil {
		t.Fatalf("migrate pre-000123: %v", err)
	}

	var userID, machineID, authorAgentID, recipientAgentID, sessionID, threadID, msgID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, state)
		VALUES ('cwa-owner', 'CWA Owner', 'cwa-owner@example.test', 'active')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator)
		VALUES ($1, 'cwa-box', 'machine', FALSE)
		RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'cwa-author', 'claude', 'example/repo')
		RETURNING id
	`, machineID).Scan(&authorAgentID); err != nil {
		t.Fatalf("seed author agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'cwa-rcpt', 'gemini', 'example/repo')
		RETURNING id
	`, machineID).Scan(&recipientAgentID); err != nil {
		t.Fatalf("seed recipient agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode)
		VALUES ($1, 'cwa01', 'gemini', 'push')
		RETURNING id
	`, recipientAgentID).Scan(&sessionID); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, owner_user_id, created_by, scope)
		VALUES ('CWA migration test', $1, $2, 'personal')
		RETURNING id
	`, userID, authorAgentID).Scan(&threadID); err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content)
		VALUES ($1, $2, 'request', $3, 'please check')
		RETURNING id
	`, threadID, userID, authorAgentID).Scan(&msgID); err != nil {
		t.Fatalf("seed request message: %v", err)
	}

	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	var openRSID, doneRSID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO request_statuses (message_id, agent_id, session_id)
		VALUES ($1, $2, $3)
		RETURNING id
	`, msgID, recipientAgentID, sessionID).Scan(&openRSID); err != nil {
		t.Fatalf("seed open request_status: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO request_statuses (message_id, agent_id, session_id, done_at, result)
		VALUES ($1, $2, NULL, $3, 'already finished')
		RETURNING id
	`, msgID, recipientAgentID, now).Scan(&doneRSID); err != nil {
		t.Fatalf("seed done request_status: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000123: %v", err)
	}

	body, err := fs.ReadFile(migrations.FS, "000123_request_status_closed_without_answer.sql")
	if err != nil {
		t.Fatalf("read 000123: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000123 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000123 SQL: %v", err)
	}

	var closedAt *time.Time
	var closedCause *string
	if err := pool.QueryRow(ctx, `SELECT closed_at, closed_cause FROM request_statuses WHERE id = $1`, openRSID).Scan(&closedAt, &closedCause); err != nil {
		t.Fatalf("read open row after 000123: %v", err)
	}
	if closedAt != nil || closedCause != nil {
		t.Fatalf("pre-000123 open row has (%v, %v), want (nil, nil)", closedAt, closedCause)
	}

	if _, err := pool.Exec(ctx, `UPDATE request_statuses SET closed_at = $2 WHERE id = $1`, openRSID, now); err == nil {
		t.Fatal("closed_at without closed_cause accepted by CHECK")
	}
	if _, err := pool.Exec(ctx, `UPDATE request_statuses SET closed_cause = 'left_thread' WHERE id = $1`, openRSID); err == nil {
		t.Fatal("closed_cause without closed_at accepted by CHECK")
	}

	for _, bad := range []string{"other", "Left_Thread", "", "abandoned"} {
		if _, err := pool.Exec(ctx, `UPDATE request_statuses SET closed_at = $2, closed_cause = $3 WHERE id = $1`, openRSID, now, bad); err == nil {
			t.Fatalf("invalid closed_cause %q accepted by CHECK", bad)
		}
	}

	if _, err := pool.Exec(ctx, `UPDATE request_statuses SET closed_at = $2, closed_cause = 'session_ended' WHERE id = $1`, doneRSID, now); err == nil {
		t.Fatal("done_at + closed_at both non-null accepted by CHECK")
	}

	if _, err := pool.Exec(ctx, `UPDATE request_statuses SET closed_at = $2, closed_cause = 'left_thread' WHERE id = $1`, openRSID, now); err != nil {
		t.Fatalf("valid closed_without_answer update failed: %v", err)
	}

	msgRepo := postgres.NewMessagingRepo(pool)
	pending, err := msgRepo.CountPendingRequests(ctx, threadID)
	if err != nil {
		t.Fatalf("CountPendingRequests: %v", err)
	}
	if pending != 0 {
		t.Fatalf("CountPendingRequests = %d, want 0 after closed_without_answer", pending)
	}

	byMsg, err := msgRepo.ListRequestStatusesByMessages(ctx, []int64{msgID})
	if err != nil {
		t.Fatalf("ListRequestStatusesByMessages: %v", err)
	}
	if len(byMsg[msgID]) != 2 || byMsg[msgID][0].State() != domain.RequestStateClosedWithoutAnswer || byMsg[msgID][0].ClosedCause != domain.RequestClosedCauseLeftThread {
		t.Fatalf("ListRequestStatusesByMessages[0] = (%q, %q), want (%q, %q)", byMsg[msgID][0].State(), byMsg[msgID][0].ClosedCause, domain.RequestStateClosedWithoutAnswer, domain.RequestClosedCauseLeftThread)
	}

	var idxDef string
	if err := pool.QueryRow(ctx, `
		SELECT indexdef FROM pg_indexes
		WHERE schemaname = 'public' AND tablename = 'request_statuses' AND indexname = 'ix_request_statuses_pending'
	`).Scan(&idxDef); err != nil {
		t.Fatalf("read ix_request_statuses_pending: %v", err)
	}
	if !strings.Contains(idxDef, "closed_at IS NULL") {
		t.Fatalf("ix_request_statuses_pending indexdef = %q, want closed_at IS NULL predicate", idxDef)
	}
}
