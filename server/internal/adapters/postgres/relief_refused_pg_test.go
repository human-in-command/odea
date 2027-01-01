package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestRefusedReliefSuccessorThreadsReachItsReplacement(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 31, 14, 4, 0, 0, time.UTC)
	insertID := func(query string, args ...any) int64 {
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	userID := insertID(`INSERT INTO users (login, display_name, email) VALUES ('relief-owner', 'Alice', 'relief-owner@example.test') RETURNING id`)
	machineID := insertID(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box-relief', 'machine') RETURNING id`, userID)
	agentID := insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'builder', 'claude', 'example/repo') RETURNING id`, machineID)
	peerID := insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'reviewer', 'codex', 'example/repo') RETURNING id`, machineID)
	otherUserID := insertID(`INSERT INTO users (login, display_name, email) VALUES ('relief-other', 'Bob', 'relief-other@example.test') RETURNING id`)
	otherMachineID := insertID(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box-other', 'machine') RETURNING id`, otherUserID)
	strangerID := insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'stranger', 'codex', 'example/repo') RETURNING id`, otherMachineID)
	session := func(code, key string) int64 {
		return insertID(`INSERT INTO sessions (agent_id, code, session_key, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, $3, 'claude', 'push', $4, $4) RETURNING id`, agentID, code, key, now)
	}
	repo, sessions := postgres.NewOrchestrationRepo(pool), postgres.NewSessionRepo(pool)
	handoff := func(sessionID int64) int64 {
		due := now.Add(15 * time.Minute)
		created, err := repo.CreateHandoff(ctx, domain.Handoff{
			SessionID: sessionID, AgentID: agentID, State: domain.HandoffStateLaunch, RequesterKind: domain.RequesterKindOperator,
			RequesterHandle: "Odea", OwnerUserID: &userID, HandoffNote: "carry on", Parameters: []byte(`{"credit_switch":true}`),
			RequestedAt: now, DueAt: &due, TriggerKind: "auto",
		})
		if err != nil {
			t.Fatalf("CreateHandoff: %v", err)
		}
		return created.ID
	}
	complete := func(handoffID, from, to int64) {
		done, _, err := repo.CompleteHandoffAttachment(ctx, handoffID, from, agentID, to, "relay", nil, now)
		if err != nil || !done {
			t.Fatalf("CompleteHandoffAttachment: done=%v err=%v", done, err)
		}
	}
	participates := func(threadID, sessionID int64) bool {
		return insertID(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, threadID, sessionID) == 1
	}

	for _, order := range []struct {
		name        string
		closedFirst bool
		codes       [3]string
	}{
		{"refused then closed", false, [3]string{"aaaa1", "aaaa2", "aaaa3"}},
		{"closed then refused", true, [3]string{"bbbb1", "bbbb2", "bbbb3"}},
	} {
		original := session(order.codes[0], order.codes[0])
		refused := session(order.codes[1], order.codes[1])
		replacement := session(order.codes[2], order.codes[2])
		threadID := insertID(`INSERT INTO threads (subject, owner_user_id, scope, access, created_by, last_activity_at)
			VALUES ($1, $2, 'personal', 'free', $3, $4) RETURNING id`, order.name, userID, peerID, now)
		exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $5), ($1, $4, NULL, 'member', $5)`, threadID, agentID, original, peerID, now)
		exec(`INSERT INTO thread_receipts (session_id, thread_id, received_upto, mode) VALUES ($1, $2, 0, 'push')`, original, threadID)
		foreignID := insertID(`INSERT INTO threads (subject, owner_user_id, scope, access, created_by, last_activity_at)
			VALUES ($1, $2, 'personal', 'free', $3, $4) RETURNING id`, "foreign "+order.name, otherUserID, strangerID, now)
		unread := insertID(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
			VALUES ($1, $2, 'message', $3, 'before the invitation', $4) RETURNING id`, foreignID, otherUserID, strangerID, now)
		exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, reads_from)
			VALUES ($1, $2, $3, 'member', $5, $6), ($1, $4, NULL, 'member', $5, 0)`, foreignID, agentID, original, strangerID, now, unread+1)
		exec(`INSERT INTO thread_receipts (session_id, thread_id, received_upto, mode) VALUES ($1, $2, 0, 'push')`, original, foreignID)
		exec(`UPDATE thread_participants SET woken_by_all = FALSE WHERE thread_id = $1 AND session_id = $2`, threadID, original)
		held := insertID(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
			VALUES ($1, $2, 'message', $3, 'held', $4) RETURNING id`, threadID, userID, peerID, now)
		exec(`UPDATE sessions SET inbox_msg_cursor = $2 WHERE id = ANY($1)`, []int64{original, refused, replacement}, held)
		complete(handoff(original), original, refused)

		found, err := repo.FindReliefSuccessorByKey(ctx, machineID, order.codes[1])
		if err != nil || found != refused {
			t.Fatalf("%s: FindReliefSuccessorByKey = %d, %v, want %d", order.name, found, err, refused)
		}
		var next int64
		if !order.closedFirst {
			next = handoff(refused)
		}
		if _, err := sessions.CloseSession(ctx, refused, apiv3.SessionEndSessionLeft, now); err != nil {
			t.Fatalf("%s: CloseSession: %v", order.name, err)
		}
		if participates(threadID, refused) == order.closedFirst {
			t.Fatalf("%s: refused session still in the thread = %v", order.name, order.closedFirst == false)
		}
		if order.closedFirst {
			next = handoff(refused)
		}
		complete(next, refused, replacement)
		if !participates(threadID, replacement) || participates(threadID, refused) {
			t.Fatalf("%s: the thread did not move to the replacement", order.name)
		}
		if quiet := insertID(`SELECT count(*) FROM thread_participants p JOIN sessions s ON s.id = p.session_id
			WHERE p.thread_id = $1 AND s.id = $2 AND NOT p.woken_by_all AND s.inbox_msg_cursor < $3`, threadID, replacement, held); quiet != 1 {
			t.Fatalf("%s: the replacement is woken by everything, or its held message is lost", order.name)
		}
		if got := insertID(`SELECT reads_from FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, foreignID, replacement); got <= unread {
			t.Fatalf("%s: reads_from = %d, the history before the invitation (%d) became visible", order.name, got, unread)
		}
	}

	left := session("cccc1", "cccc1")
	pending := handoff(left)
	action := func() int64 {
		act, err := repo.CreateAction(ctx, domain.Action{
			Type: domain.ActionTypeSessionSpawn, TargetSessionID: &left, RequesterKind: domain.RequesterKindOperator, RequesterHandle: "Odea",
			Depth: 1, State: domain.ActionStateRequested, Parameters: []byte(`{}`), RequestedAt: now,
		})
		if err != nil {
			t.Fatalf("CreateAction: %v", err)
		}
		return act.ID
	}
	for _, actionID := range []int64{action(), action()} {
		if err := repo.RepointHandoffLaunch(ctx, pending, actionID, now); err != nil {
			t.Fatalf("RepointHandoffLaunch: %v", err)
		}
		if got, err := repo.GetHandoffByActionID(ctx, actionID); err != nil || got.ID != pending || got.State != domain.HandoffStateLaunch {
			t.Fatalf("handoff of action %d = %+v, %v", actionID, got, err)
		}
	}
	gone, err := postgres.NewWorkerRepo(pool).AbandonHandoff(ctx, pending, domain.HandoffAbandonLaunchFailed, "launch rejected", now)
	if err != nil || !gone {
		t.Fatalf("AbandonHandoff: done=%v err=%v", gone, err)
	}
	if err := repo.RepointHandoffLaunch(ctx, pending, action(), now); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("repoint of an abandoned handoff = %v, want a conflict", err)
	}
}
