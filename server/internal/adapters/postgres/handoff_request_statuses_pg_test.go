package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestCrossToolHandoffTransfersBoundAndNullSessionRequests(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

	insertID := func(query string, args ...any) int64 {
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}

	userID := insertID(`INSERT INTO users (login, display_name, email) VALUES ('req-owner', 'Owner', 'req-owner@example.test') RETURNING id`)
	machineID := insertID(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box-req', 'machine') RETURNING id`, userID)
	predAgentID := insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'claude-dev', 'claude', 'example/repo') RETURNING id`, machineID)
	succAgentID := insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'gemini-dev', 'gemini', 'example/repo') RETURNING id`, machineID)
	otherAgentID := insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'codex-rev', 'codex', 'example/repo') RETURNING id`, machineID)

	predSessID := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'prd01', 'claude', 'push', $2, $2) RETURNING id`, predAgentID, now)
	otherLivePredSessID := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'oth01', 'claude', 'push', $2, $2) RETURNING id`, predAgentID, now)
	succSessID := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'suc01', 'gemini', 'push', $2, $2) RETURNING id`, succAgentID, now)

	// Open thread 1: only predSessID of predAgentID participates.
	openThread1 := insertID(`
		INSERT INTO threads (subject, owner_user_id, scope, access, created_by, created_session, last_activity_at)
		VALUES ('Open thread sole pred', $1, 'personal', 'free', $2, $3, $4)
		RETURNING id
	`, userID, otherAgentID, nil, now)
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'member', $4)
	`, openThread1, predAgentID, predSessID, now); err != nil {
		t.Fatalf("insert participant openThread1: %v", err)
	}

	// Open thread 2: both predSessID AND otherLivePredSessID of predAgentID participate.
	openThread2 := insertID(`
		INSERT INTO threads (subject, owner_user_id, scope, access, created_by, created_session, last_activity_at)
		VALUES ('Open thread shared pred', $1, 'personal', 'free', $2, $3, $4)
		RETURNING id
	`, userID, otherAgentID, nil, now)
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'member', $4), ($1, $2, $5, 'member', $4)
	`, openThread2, predAgentID, predSessID, now, otherLivePredSessID); err != nil {
		t.Fatalf("insert participants openThread2: %v", err)
	}

	// Closed thread 3: predSessID participates, but thread is closed.
	closedThread3 := insertID(`
		INSERT INTO threads (subject, owner_user_id, scope, access, state, closed_at, created_by, created_session, last_activity_at)
		VALUES ('Closed thread pred', $1, 'personal', 'free', 'closed', $4, $2, $3, $4)
		RETURNING id
	`, userID, otherAgentID, nil, now)
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'member', $4)
	`, closedThread3, predAgentID, predSessID, now); err != nil {
		t.Fatalf("insert participant closedThread3: %v", err)
	}

	openThreadUnrelated := insertID(`
		INSERT INTO threads (subject, owner_user_id, scope, access, created_by, created_session, last_activity_at)
		VALUES ('Open thread unrelated to pred', $1, 'personal', 'free', $2, $3, $4)
		RETURNING id
	`, userID, otherAgentID, nil, now)

	insertReqMsg := func(threadID int64, body string) int64 {
		return insertID(`
			INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
			VALUES ($1, $2, 'request', $3, $4, $5)
			RETURNING id
		`, threadID, userID, otherAgentID, body, now)
	}

	msgBound := insertReqMsg(openThread1, "bound request")
	msgNullSole := insertReqMsg(openThread1, "null-session open request")
	msgBothRows := insertReqMsg(openThread1, "both bound and null-session rows")
	msgNullDone := insertReqMsg(openThread1, "null-session done request")
	msgNullOtherLive := insertReqMsg(openThread2, "null-session shared thread request")
	msgClosedNull := insertReqMsg(closedThread3, "closed thread null-session request")
	msgUnrelatedNull := insertReqMsg(openThreadUnrelated, "unrelated thread null-session request")

	if _, err := pool.Exec(ctx, `
		INSERT INTO request_statuses (message_id, agent_id, session_id, done_at, result) VALUES
		($1, $8, $9, NULL, NULL),
		($2, $8, NULL, NULL, NULL),
		($3, $8, $9, NULL, NULL),
		($3, $8, NULL, NULL, NULL),
		($4, $8, NULL, $10, 'already done'),
		($5, $8, NULL, NULL, NULL),
		($6, $8, NULL, NULL, NULL),
		($7, $8, NULL, NULL, NULL)
	`, msgBound, msgNullSole, msgBothRows, msgNullDone, msgNullOtherLive, msgClosedNull, msgUnrelatedNull, predAgentID, predSessID, now); err != nil {
		t.Fatalf("seed request_statuses: %v", err)
	}

	orchRepo := postgres.NewOrchestrationRepo(pool)
	due := now.Add(10 * time.Minute)
	handoff, err := orchRepo.CreateHandoff(ctx, domain.Handoff{
		SessionID:       predSessID,
		AgentID:         predAgentID,
		State:           domain.HandoffStateLaunch,
		RequesterKind:   "human",
		RequesterHandle: "owner",
		OwnerUserID:     &userID,
		HandoffNote:     "cross-tool relay",
		RequestedAt:     now,
		DueAt:           &due,
		TriggerKind:     "manual",
	})
	if err != nil {
		t.Fatalf("CreateHandoff: %v", err)
	}

	done, _, err := orchRepo.CompleteHandoffAttachment(ctx, handoff.ID, predSessID, succAgentID, succSessID, "relay", nil, now.Add(time.Second))
	if err != nil || !done {
		t.Fatalf("CompleteHandoffAttachment: done=%v err=%v", done, err)
	}

	type rsRow struct {
		agentID   int64
		sessionID *int64
	}
	readRows := func(msgID int64) []rsRow {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT agent_id, session_id FROM request_statuses WHERE message_id = $1 ORDER BY id`, msgID)
		if err != nil {
			t.Fatalf("query request_statuses(%d): %v", msgID, err)
		}
		defer rows.Close()
		var out []rsRow
		for rows.Next() {
			var r rsRow
			if err := rows.Scan(&r.agentID, &r.sessionID); err != nil {
				t.Fatalf("scan request_status(%d): %v", msgID, err)
			}
			out = append(out, r)
		}
		return out
	}

	assertSingle := func(msgID int64, wantAgent int64, wantSess *int64) {
		t.Helper()
		rows := readRows(msgID)
		if len(rows) != 1 {
			t.Fatalf("msg %d: got %d rows %+v, want 1", msgID, len(rows), rows)
		}
		if rows[0].agentID != wantAgent {
			t.Fatalf("msg %d: agent_id=%d, want %d", msgID, rows[0].agentID, wantAgent)
		}
		if (rows[0].sessionID == nil) != (wantSess == nil) || (wantSess != nil && *rows[0].sessionID != *wantSess) {
			t.Fatalf("msg %d: session_id=%v, want %v", msgID, rows[0].sessionID, wantSess)
		}
	}

	assertSingle(msgBound, succAgentID, &succSessID)
	assertSingle(msgNullSole, succAgentID, &succSessID)
	assertSingle(msgBothRows, succAgentID, &succSessID)
	assertSingle(msgNullDone, predAgentID, nil)
	assertSingle(msgNullOtherLive, predAgentID, nil)
	assertSingle(msgClosedNull, predAgentID, nil)
	assertSingle(msgUnrelatedNull, predAgentID, nil)
}
