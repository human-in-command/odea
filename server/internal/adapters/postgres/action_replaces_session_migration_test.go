package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestActionReplacesSessionMigration000160(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000160_")); err != nil {
		t.Fatalf("migrate pre-000160: %v", err)
	}
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed insert: %v\n%s", err, query)
		}
		return id
	}
	owner := func(login, machine, code string) (userID, agentID, sessionID int64) {
		userID = insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
			VALUES ($1, 'Alice', $1 || '@example.test', FALSE, now()) RETURNING id`, login)
		machineID := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
			VALUES ($1, $2, 'machine', now()) RETURNING id`, userID, machine)
		agentID = insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
			VALUES ($1, 'codex', $2, 'repo-a', now(), now()) RETURNING id`, machineID, machine+"-dev")
		sessionID = insert(`INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'lot', 'codex', 'push', now(), now()) RETURNING id`, agentID, code)
		return userID, agentID, sessionID
	}
	alice, aliceAgent, aliceSession := owner("alice-replaces", "replacebox", "aaaaa")
	_, otherAgent, otherSession := owner("other-replaces", "otherbox", "bbbbb")
	thread := insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Replacement', $1, now(), 'open', 'personal', $2, now()) RETURNING id`, aliceAgent, alice)
	insert(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role)
		VALUES ($1, $2, $3, 'creator') RETURNING id`, thread, aliceAgent, aliceSession)
	insert(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role)
		VALUES ($1, $2, $3, 'member') RETURNING id`, thread, otherAgent, otherSession)
	spawn := `INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state)
		VALUES ($1, $2, 'operator', 'alice@odea', 1, 'failed') RETURNING id`
	launch := insert(spawn, domain.ActionTypeSessionSpawn, aliceSession)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000160: %v", err)
	}

	repo := postgres.NewOrchestrationRepo(pool)
	holder := func() domain.RoleHolder {
		t.Helper()
		holders, err := repo.ListRoleHolders(ctx, alice, thread, "lot")
		if err != nil || len(holders) != 1 || holders[0].SessionID != aliceSession {
			t.Fatalf("role holders of the launching owner only: %v %+v", err, holders)
		}
		return holders[0]
	}
	if holder().Replaced {
		t.Fatal("an older launch replaces a session")
	}
	if _, err := pool.Exec(ctx, `UPDATE actions SET replaces_session_id = $1 WHERE id = $2`, aliceSession, launch); err != nil {
		t.Fatalf("link the replacement: %v", err)
	}
	if holder().Replaced {
		t.Fatal("a launch that failed before opening still replaces")
	}
	successor := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at, ended_at, end_reason)
		VALUES ($1, 'ccccc', 'codex', 'push', now(), now(), now(), 'expired') RETURNING id`, aliceAgent)
	if _, err := pool.Exec(ctx, `UPDATE actions SET result_session_id = $1 WHERE id = $2`, successor, launch); err != nil {
		t.Fatalf("open the successor: %v", err)
	}
	if !holder().Replaced {
		t.Fatal("a session whose successor opened then ended is no longer replaced")
	}
	replacedLine := domain.HandoffReplacedContent("new", "old")
	lineData := []byte(`{"cause":"handoff","handoff":{"stage":"replaced","predecessor":"old","successor":"new"}}`)
	lineID, err := repo.PostThreadSystemMessage(ctx, thread, replacedLine, "invited", lineData, time.Now())
	if err != nil || lineID == 0 {
		t.Fatalf("post the replacement line: %d %v", lineID, err)
	}
	sessions := postgres.NewSessionRepo(pool)
	state := domain.DeliverySessionState{SessionID: aliceSession, AgentID: aliceAgent}
	fetch := func() []domain.DeliveryItem {
		t.Helper()
		items, err := repo.FetchUndeliveredItems(ctx, state, 0, 0, 100)
		if err != nil {
			t.Fatalf("fetch the held items: %v", err)
		}
		return items
	}
	pending := func() int {
		t.Helper()
		count, err := sessions.CountInboxPending(ctx, aliceAgent, aliceSession, time.Now().Add(-time.Hour))
		if err != nil {
			t.Fatalf("count pending: %v", err)
		}
		return count
	}
	if items, count := fetch(), pending(); len(items) != 0 || count != 0 {
		t.Fatalf("the line alone wakes or counts: %d pending, %+v", count, items)
	}
	held := insert(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'message', $3, $4, 'held while paused', now()) RETURNING id`, thread, alice, otherAgent, otherSession)
	items := fetch()
	var gotHeld, gotLine bool
	for _, item := range items {
		gotHeld = gotHeld || item.MessageID == held
		gotLine = gotLine || item.MessageID == lineID
	}
	if !gotHeld || !gotLine {
		t.Fatalf("held message %v, replacement line %v: %+v", gotHeld, gotLine, items)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO thread_receipts (session_id, thread_id, received_upto, mode)
		VALUES ($1, $2, $3, 'push')`, aliceSession, thread, held); err != nil {
		t.Fatalf("acknowledge: %v", err)
	}
	if again := fetch(); len(again) != 0 {
		t.Fatalf("delivered twice: %+v", again)
	}
}
