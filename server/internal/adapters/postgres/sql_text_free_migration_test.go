package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestMigration000102RelaxedChecksAndDuplicateLaunchBrief(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)

	assertMigration000102Schema(t, ctx, pool)

	userID := pgSeedOne(t, ctx, pool, `INSERT INTO users (login, display_name, email, state) VALUES ('fp-user', 'FP User', 'fp@example.test', 'active') RETURNING id`)
	machID := pgSeedOne(t, ctx, pool, `INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('fp-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
	agentID := pgSeedOne(t, ctx, pool, `INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'codex', 'codex', 'odea', $2, $2) RETURNING id`, machID, now)
	sess1 := pgSeedOne(t, ctx, pool, `INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'fp001', 'codex', 'push', $2, $2) RETURNING id`, agentID, now)
	sess2 := pgSeedOne(t, ctx, pool, `INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'fp002', 'codex', 'push', $2, $2) RETURNING id`, agentID, now)
	thread1 := pgSeedOne(t, ctx, pool, `INSERT INTO threads (subject, created_by, state, scope, owner_user_id, goal, created_at, last_activity_at)
	                VALUES ('Duplicate brief test', $1, 'open', 'personal', $2, $3, $4, $4) RETURNING id`,
		agentID, userID, strings.Repeat("c", 450), now)
	thread2 := pgSeedOne(t, ctx, pool, `INSERT INTO threads (subject, created_by, state, scope, owner_user_id, created_at, last_activity_at)
	                VALUES ('Second thread', $1, 'open', 'personal', $2, $3, $3) RETURNING id`,
		agentID, userID, now)

	longCipher := strings.Repeat("x", 450)
	longMsgID := pgSeedOne(t, ctx, pool, `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, summary, created_at)
	                  VALUES ($1, $2, 'request', $3, 'body', $4, $5) RETURNING id`,
		thread1, userID, agentID, longCipher, now)
	pgExec(t, ctx, pool, `INSERT INTO request_statuses (message_id, agent_id, result) VALUES ($1, $2, $3)`, longMsgID, agentID, longCipher)

	actor1 := domain.Actor{Kind: domain.ActorSession, UserID: userID, AgentID: agentID, SessionID: sess1}
	actor2 := domain.Actor{Kind: domain.ActorSession, UserID: userID, AgentID: agentID, SessionID: sess2}
	recordSpawn := func(tid, msgID int64) {
		pgExec(t, ctx, pool, `INSERT INTO actions (type, origin_thread_id, requester_kind, requester_agent_id, requester_session_id, requester_handle, depth, state, parameters, requested_at)
		      VALUES ($1, $2, 'agent', $3, $4, 'codex@fp-box', 1, 'requested', jsonb_build_object('machine_id', $5::bigint, 'brief_message_id', $6::bigint), $7)`,
			domain.ActionTypeSessionSpawn, tid, agentID, sess1, machID, msgID, now)
	}

	unkeyedRepo := postgres.NewOrchestrationRepo(pool)
	msg1, err := unkeyedRepo.PostLaunchBriefMessage(ctx, thread1, userID, actor1, "Deploy service A", "summary", now)
	if err != nil || msg1 <= 0 {
		t.Fatalf("PostLaunchBriefMessage(unkeyed) = (%d, %v)", msg1, err)
	}
	recordSpawn(thread1, msg1)
	if got := pgSeedOne(t, ctx, pool, `SELECT last_message_id FROM threads WHERE id = $1`, thread1); got != msg1 {
		t.Fatalf("last_message_id = %d, want the launch brief %d", got, msg1)
	}
	if m1Dup, err := unkeyedRepo.PostLaunchBriefMessage(ctx, thread1, userID, actor1, "Deploy service A", "summary", now.Add(time.Second)); err != nil || m1Dup != msg1 {
		t.Fatalf("unkeyed duplicate brief returned msg %d, want %d (err=%v)", m1Dup, msg1, err)
	}
	if mDiffSess, err := unkeyedRepo.PostLaunchBriefMessage(ctx, thread1, userID, actor2, "Deploy service A", "summary", now); err != nil || mDiffSess == msg1 {
		t.Fatalf("different session = (%d, %v), want != %d", mDiffSess, err, msg1)
	}
	if mDiffThread, err := unkeyedRepo.PostLaunchBriefMessage(ctx, thread2, userID, actor1, "Deploy service A", "summary", now); err != nil || mDiffThread == msg1 {
		t.Fatalf("different thread = (%d, %v), want != %d", mDiffThread, err, msg1)
	}

	verifyKeyedDuplicateBrief(t, ctx, pool, userID, thread1, actor1, recordSpawn, now)
}

func assertMigration000102Schema(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	var colCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM information_schema.columns
		WHERE table_schema = current_schema()
		  AND table_name = 'messages'
		  AND column_name = 'launch_brief_fingerprint'
	`).Scan(&colCount); err != nil || colCount != 1 {
		t.Fatalf("messages.launch_brief_fingerprint count=%d err=%v, want 1", colCount, err)
	}
	var idxCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM pg_indexes
		WHERE schemaname = current_schema()
		  AND tablename = 'messages'
		  AND indexname = 'ix_messages_launch_brief_fingerprint'
	`).Scan(&idxCount); err != nil || idxCount != 1 {
		t.Fatalf("ix_messages_launch_brief_fingerprint count=%d err=%v, want 1", idxCount, err)
	}
}

func verifyKeyedDuplicateBrief(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID, thread1 int64, actor1 domain.Actor, recordSpawn func(int64, int64), now time.Time) {
	t.Helper()
	keyA, keyB := strings.Repeat("a1", 32), strings.Repeat("b2", 32)
	ringV1, err := domain.NewSecretKeyRingFromHex("v1", keyA)
	if err != nil {
		t.Fatalf("NewSecretKeyRingFromHex v1: %v", err)
	}
	ringV2, err := domain.NewSecretKeyRingFromHex("v2", keyB)
	if err != nil {
		t.Fatalf("NewSecretKeyRingFromHex v2: %v", err)
	}
	if err := ringV2.AddFormerKeys("v1:" + keyA); err != nil {
		t.Fatalf("AddFormerKeys: %v", err)
	}

	keyedV1 := postgres.NewOrchestrationRepo(pool).WithSecretKeys(ringV1)
	msg2, err := keyedV1.PostLaunchBriefMessage(ctx, thread1, userID, actor1, "Keyed brief B", "", now)
	if err != nil || msg2 <= 0 {
		t.Fatalf("PostLaunchBriefMessage(v1) = (%d, %v)", msg2, err)
	}
	recordSpawn(thread1, msg2)

	pgExec(t, ctx, pool, `UPDATE messages SET content = 'opaque-ciphertext-payload' WHERE id = $1`, msg2)

	if m2DupV1, err := keyedV1.PostLaunchBriefMessage(ctx, thread1, userID, actor1, "Keyed brief B", "", now.Add(time.Second)); err != nil || m2DupV1 != msg2 {
		t.Fatalf("keyed v1 duplicate returned %d, want %d (err=%v)", m2DupV1, msg2, err)
	}
	keyedV2 := postgres.NewOrchestrationRepo(pool).WithSecretKeys(ringV2)
	if m2DupV2, err := keyedV2.PostLaunchBriefMessage(ctx, thread1, userID, actor1, "Keyed brief B", "", now.Add(2*time.Second)); err != nil || m2DupV2 != msg2 {
		t.Fatalf("keyed v2 rotation duplicate returned %d, want %d (err=%v)", m2DupV2, msg2, err)
	}
	if m3, err := keyedV2.PostLaunchBriefMessage(ctx, thread1, userID, actor1, "Different brief C", "", now); err != nil || m3 == msg2 {
		t.Fatalf("distinct keyed brief = (%d, %v), want != %d", m3, err, msg2)
	}
}

func pgSeedOne(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
		t.Fatalf("seed %q: %v", query, err)
	}
	return id
}

func pgExec(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx, query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}
