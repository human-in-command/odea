package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
	"odea/server/internal/testmessaging"
	"odea/shared/apiv3"
)

func TestLeaveThreadAndSessionEndRequestsPG(t *testing.T) {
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

	userID := insertID(`INSERT INTO users (login, display_name, email) VALUES ('leave-owner', 'Owner', 'leave-owner@example.test') RETURNING id`)
	machineID := insertID(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box-leave', 'machine') RETURNING id`, userID)
	agentA := insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'gemini-a', 'gemini', 'example/repo') RETURNING id`, machineID)
	agentB := insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'codex-b', 'codex', 'example/repo') RETURNING id`, machineID)

	sessA1 := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'sa001', 'gemini', 'push', $2, $2) RETURNING id`, agentA, now)
	sessA2 := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'sa002', 'gemini', 'push', $2, $2) RETURNING id`, agentA, now)
	sessB := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'sb001', 'codex', 'push', $2, $2) RETURNING id`, agentB, now)
	sessHib := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'sh001', 'gemini', 'push', $2, $2) RETURNING id`, agentA, now)
	sessLaunch := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'sl001', 'gemini', 'push', $2, $2) RETURNING id`, agentA, now)
	sessExp := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'se001', 'gemini', 'push', $2, $2) RETURNING id`, agentA, now)

	threadID := insertID(`
		INSERT INTO threads (subject, owner_user_id, scope, access, created_by, created_session, last_activity_at)
		VALUES ('Leave and end', $1, 'personal', 'free', $2, $3, $4)
		RETURNING id
	`, userID, agentB, sessB, now)

	for _, p := range []struct {
		agent int64
		sess  int64
	}{
		{agentB, sessB}, {agentA, sessA1}, {agentA, sessA2}, {agentA, sessHib}, {agentA, sessLaunch}, {agentA, sessExp},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)
		`, threadID, p.agent, p.sess, now); err != nil {
			t.Fatalf("insert participant %d: %v", p.sess, err)
		}
	}

	insertReq := func(body string) int64 {
		return insertID(`
			INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
			VALUES ($1, $2, 'request', $3, $4, $5, $6)
			RETURNING id
		`, threadID, userID, agentB, sessB, body, now)
	}

	reqA1 := insertReq("req for A1")
	reqA2 := insertReq("req for A2")
	reqANull := insertReq("req for A null")
	reqHib := insertReq("req for hibernated")
	reqLaunch := insertReq("req for launch")
	reqExp := insertReq("req for expired")

	if _, err := pool.Exec(ctx, `
		INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES
		($1, $7, $8),
		($2, $7, $9),
		($3, $7, NULL),
		($4, $7, $10),
		($5, $7, $11),
		($6, $7, $12)
	`, reqA1, reqA2, reqANull, reqHib, reqLaunch, reqExp, agentA, sessA1, sessA2, sessHib, sessLaunch, sessExp); err != nil {
		t.Fatalf("seed request_statuses: %v", err)
	}

	msgRepo := postgres.NewMessagingRepo(pool)
	svc := testmessaging.New(postgres.NewTxManager(pool), msgRepo, postgres.NewAuthRepo(pool), nil, ports.NewFakeClock(now))
	actorA1 := domain.Actor{Kind: domain.ActorSession, UserID: userID, AgentID: agentA, SessionID: sessA1, AgentName: "gemini-a", MachineName: "box-leave", SessionCode: "sa001"}

	if _, err := svc.LeaveThread(ctx, actorA1, threadID, "stepping out", false); err == nil {
		t.Fatal("LeaveThread without confirm succeeded, want 409")
	} else {
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 409 || ref.Code != apiv3.CodePendingRequests {
			t.Fatalf("LeaveThread err = %v, want 409 pending_requests", err)
		}
	}
	res, err := svc.LeaveThread(ctx, actorA1, threadID, "stepping out", true)
	if err != nil {
		t.Fatalf("LeaveThread(confirm=true): %v", err)
	}
	if len(res.ClosedRequests) != 1 || res.ClosedRequests[0] != reqA1 {
		t.Fatalf("ClosedRequests = %v, want [%d]", res.ClosedRequests, reqA1)
	}

	assertClosedCause := func(msgID int64, sessID *int64, want string) {
		t.Helper()
		var cause *string
		var qErr error
		if sessID == nil {
			qErr = pool.QueryRow(ctx, `SELECT closed_cause FROM request_statuses WHERE message_id = $1 AND session_id IS NULL`, msgID).Scan(&cause)
		} else {
			qErr = pool.QueryRow(ctx, `SELECT closed_cause FROM request_statuses WHERE message_id = $1 AND session_id = $2`, msgID, *sessID).Scan(&cause)
		}
		if qErr != nil {
			t.Fatalf("query closed_cause(%d,%v): %v", msgID, sessID, qErr)
		}
		if want == "" {
			if cause != nil {
				t.Fatalf("closed_cause(%d,%v) = %q, want nil", msgID, sessID, *cause)
			}
			return
		}
		if cause == nil || *cause != want {
			t.Fatalf("closed_cause(%d,%v) = %v, want %q", msgID, sessID, cause, want)
		}
	}
	assertClosedCause(reqA1, &sessA1, "left_thread")
	assertClosedCause(reqANull, nil, "")

	orchRepo := postgres.NewOrchestrationRepo(pool)
	dueAt := now.Add(time.Hour)
	if _, err := orchRepo.CreateHandoff(ctx, domain.Handoff{
		SessionID: sessHib, AgentID: agentA, State: domain.HandoffStateHibernated,
		HandoffNote: "hibernated note", RequesterKind: "human", RequesterHandle: "owner",
		RequestedAt: now, OwnerUserID: &userID,
	}); err != nil {
		t.Fatalf("create hibernated handoff: %v", err)
	}
	if _, err := orchRepo.CreateHandoff(ctx, domain.Handoff{
		SessionID: sessLaunch, AgentID: agentA, State: domain.HandoffStateLaunch,
		HandoffNote: "launch note", DueAt: &dueAt, RequesterKind: "human", RequesterHandle: "owner",
		RequestedAt: now, OwnerUserID: &userID,
	}); err != nil {
		t.Fatalf("create launch handoff: %v", err)
	}

	sessRepo := postgres.NewSessionRepo(pool)
	if _, err := sessRepo.CloseSession(ctx, sessHib, apiv3.SessionEndHibernated, now); err != nil {
		t.Fatalf("CloseSession(hibernated): %v", err)
	}
	if _, err := sessRepo.CloseSession(ctx, sessLaunch, apiv3.SessionEndHandoff, now); err != nil {
		t.Fatalf("CloseSession(launch): %v", err)
	}
	assertClosedCause(reqHib, &sessHib, "")
	assertClosedCause(reqLaunch, &sessLaunch, "")

	if _, err := sessRepo.CloseSession(ctx, sessA2, apiv3.SessionEndStopRequested, now); err != nil {
		t.Fatalf("CloseSession(sessA2): %v", err)
	}
	assertClosedCause(reqA2, &sessA2, "session_ended")
	assertClosedCause(reqANull, nil, "")

	workerRepo := postgres.NewWorkerRepo(pool)
	if _, err := pool.Exec(ctx, `UPDATE sessions SET ended_at = $2, end_reason = 'expired' WHERE id = $1`, sessExp, now); err != nil {
		t.Fatalf("mark sessExp ended: %v", err)
	}
	if _, err := workerRepo.RemoveExpiredSessionFromThreads(ctx, workerports.ExpiredSession{
		SessionID: sessExp, AgentID: agentA, AgentName: "gemini-a", MachineName: "box-leave", Code: "se001",
	}, now); err != nil {
		t.Fatalf("RemoveExpiredSessionFromThreads: %v", err)
	}
	assertClosedCause(reqExp, &sessExp, "session_ended")
}
