package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

type departureTestBench struct {
	pool      *pgxpool.Pool
	ctx       context.Context
	now       time.Time
	userID    int64
	agentID   int64
	peerID    int64
	peerSess  int64
	orchRepo  *postgres.OrchestrationRepo
	sessRepo  *postgres.SessionRepo
	msgSvc    *messagingapp.Service
	insertID  func(query string, args ...any) int64
	execQuery func(query string, args ...any)
}

func newDepartureTestBench(t *testing.T) *departureTestBench {
	t.Helper()
	pool := testpg.NewDatabase(t)
	ctx := context.Background()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	bench := &departureTestBench{
		pool:     pool,
		ctx:      ctx,
		now:      now,
		orchRepo: postgres.NewOrchestrationRepo(pool),
		sessRepo: postgres.NewSessionRepo(pool),
		msgSvc:   testmessaging.New(postgres.NewTxManager(pool), postgres.NewMessagingRepo(pool), postgres.NewAuthRepo(pool), &recordingEventBus{}, ports.NewFakeClock(now)),
		insertID: func(query string, args ...any) int64 {
			var rowID int64
			if err := pool.QueryRow(ctx, query, args...).Scan(&rowID); err != nil {
				t.Fatalf("seed %q: %v", query, err)
			}
			return rowID
		},
		execQuery: func(query string, args ...any) {
			if _, err := pool.Exec(ctx, query, args...); err != nil {
				t.Fatalf("seed %q: %v", query, err)
			}
		},
	}
	bench.userID = bench.insertID(`INSERT INTO users (login, display_name, email) VALUES ('dep-owner', 'Owner', 'dep-owner@example.test') RETURNING id`)
	machineID := bench.insertID(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box-dep', 'machine') RETURNING id`, bench.userID)
	bench.agentID = bench.insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'worker', 'opencode', 'example/repo') RETURNING id`, machineID)
	bench.peerID = bench.insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'lead', 'claude', 'example/repo') RETURNING id`, machineID)
	peerSess, err := bench.sessRepo.CreateSession(ctx, domain.Session{
		AgentID: bench.peerID, Code: "peer1", SessionKey: "peer1", Adapter: "claude", WakeMode: "push", StartedAt: now,
	})
	if err != nil {
		t.Fatalf("CreateSession(peer): %v", err)
	}
	bench.peerSess = peerSess.ID
	return bench
}

func (bench *departureTestBench) createWorkerSession(t *testing.T, code string) int64 {
	t.Helper()
	sess, err := bench.sessRepo.CreateSession(bench.ctx, domain.Session{
		AgentID: bench.agentID, Code: code, SessionKey: code, Adapter: "opencode", WakeMode: "push", StartedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("CreateSession(%s): %v", code, err)
	}
	return sess.ID
}

func (bench *departureTestBench) threadMessages(t *testing.T, threadID int64) []string {
	t.Helper()
	rows, err := bench.pool.Query(bench.ctx, `SELECT content FROM messages WHERE thread_id = $1 ORDER BY id ASC`, threadID)
	if err != nil {
		t.Fatalf("list messages for thread %d: %v", threadID, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err != nil {
			t.Fatalf("scan message: %v", err)
		}
		out = append(out, content)
	}
	return out
}

func TestHandoffOldSessionArrivalAndDepartureSuppressedPG(t *testing.T) {
	bench := newDepartureTestBench(t)
	predID := bench.createWorkerSession(t, "old01")
	succID := bench.createWorkerSession(t, "new01")
	threadID := bench.insertID(`
		INSERT INTO threads (subject, owner_user_id, scope, access, created_by, created_session, mandate_mode, mandate_holder, mandate_session, mandate_since, last_activity_at)
		VALUES ('Handoff thread', $1, 'personal', 'free', $2, $3, 'fixed', $2, $3, $4, $4)
		RETURNING id
	`, bench.userID, bench.agentID, predID, bench.now)
	bench.execQuery(`
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'member', $6), ($1, $4, $5, 'creator', $6)
	`, threadID, bench.peerID, bench.peerSess, bench.agentID, predID, bench.now)

	due := bench.now.Add(15 * time.Minute)
	handoff, err := bench.orchRepo.CreateHandoff(bench.ctx, domain.Handoff{
		SessionID: predID, AgentID: bench.agentID, State: domain.HandoffStateLaunch,
		RequesterKind: domain.RequesterKindOperator, RequesterHandle: "Odea",
		OwnerUserID: &bench.userID, HandoffNote: "carry on", RequestedAt: bench.now, DueAt: &due, TriggerKind: "auto",
	})
	if err != nil {
		t.Fatalf("CreateHandoff: %v", err)
	}
	done, _, err := bench.orchRepo.CompleteHandoffAttachment(bench.ctx, handoff.ID, predID, bench.agentID, succID, "relay", nil, bench.now)
	if err != nil || !done {
		t.Fatalf("CompleteHandoffAttachment: done=%v err=%v", done, err)
	}

	oldActor := domain.Actor{Kind: domain.ActorSession, UserID: bench.userID, AgentID: bench.agentID, SessionID: predID, AgentName: "worker", MachineName: "box-dep"}
	joinRes, err := bench.msgSvc.JoinThread(bench.ctx, oldActor, threadID, "late write")
	if err != nil || joinRes.Added {
		t.Fatalf("old session JoinThread = (%+v, %v), want Added=false", joinRes, err)
	}
	if predCount := bench.insertID(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, threadID, predID); predCount != 0 {
		t.Fatalf("old session re-enrolled in thread_participants (%d rows)", predCount)
	}
	for _, content := range bench.threadMessages(t, threadID) {
		if strings.Contains(content, "came on its own") {
			t.Fatalf("unexpected arrival line in thread: %q", content)
		}
	}

	bench.execQuery(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`, threadID, bench.agentID, predID, bench.now.Add(time.Second))
	if _, err := bench.sessRepo.CloseSession(bench.ctx, predID, apiv3.SessionEndSessionLeft, bench.now.Add(2*time.Second)); err != nil {
		t.Fatalf("CloseSession(pred): %v", err)
	}
	if predCount := bench.insertID(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, threadID, predID); predCount != 0 {
		t.Fatalf("old session residual row not removed on CloseSession")
	}
	if succCount := bench.insertID(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, threadID, succID); succCount != 1 {
		t.Fatalf("successor participation missing after old session closed")
	}
	for _, content := range bench.threadMessages(t, threadID) {
		if strings.Contains(content, "left the thread: session ended") {
			t.Fatalf("unexpected departure line while successor works in thread: %q", content)
		}
	}
	var createdSession, mandateSession *int64
	if err := bench.pool.QueryRow(bench.ctx, `SELECT created_session, mandate_session FROM threads WHERE id = $1`, threadID).Scan(&createdSession, &mandateSession); err != nil {
		t.Fatalf("read thread rights: %v", err)
	}
	if createdSession == nil || *createdSession != succID || mandateSession == nil || *mandateSession != succID {
		t.Fatalf("rights = (created=%v, mandate=%v), want both %d", createdSession, mandateSession, succID)
	}
}

func TestNormalSessionDepartureStillEmittedPG(t *testing.T) {
	bench := newDepartureTestBench(t)
	normalID := bench.createWorkerSession(t, "norm1")
	threadID := bench.insertID(`
		INSERT INTO threads (subject, owner_user_id, scope, access, created_by, created_session, mandate_mode, mandate_holder, mandate_session, mandate_since, last_activity_at)
		VALUES ('Normal thread', $1, 'personal', 'free', $2, $3, 'fixed', $2, $3, $4, $4)
		RETURNING id
	`, bench.userID, bench.agentID, normalID, bench.now)
	bench.execQuery(`
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'creator', $6), ($1, $4, $5, 'member', $6)
	`, threadID, bench.agentID, normalID, bench.peerID, bench.peerSess, bench.now)

	if _, err := bench.sessRepo.CloseSession(bench.ctx, normalID, apiv3.SessionEndSessionLeft, bench.now.Add(time.Second)); err != nil {
		t.Fatalf("CloseSession(normal): %v", err)
	}
	foundDeparture := false
	for _, content := range bench.threadMessages(t, threadID) {
		if strings.Contains(content, "left the thread: session ended") {
			foundDeparture = true
		}
	}
	if !foundDeparture {
		t.Fatalf("normal session stop did not emit departure line; messages=%v", bench.threadMessages(t, threadID))
	}
}
