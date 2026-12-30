package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testmessaging"
)

func TestReactionBreadcrumbReachesLiveHandoffSuccessorPG(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

	insert := func(what, query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", what, err)
		}
		return id
	}
	exec := func(what, query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed %s: %v", what, err)
		}
	}

	userID := insert("user", `INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('alice_handoff', 'Alice', 'alice@example.test', FALSE, $1) RETURNING id`, now)
	machineID := insert("machine", `INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'handoff-host', 'machine', $2) RETURNING id`, userID, now)
	agent := func(name string) int64 {
		return insert("agent "+name, `INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
			VALUES ($1, 'claude-code', $2, 'example/repo', $3, $3) RETURNING id`, machineID, name, now)
	}
	agentA := agent("handoff-a")
	agentC := agent("handoff-c")

	session := func(agentID int64, code string, ended bool) int64 {
		var endedAt *time.Time
		var endReason *string
		if ended {
			endedAt = &now
			reason := "restarted"
			endReason = &reason
		}
		return insert("session "+code, `INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at, ended_at, end_reason)
			VALUES ($1, $2, 'claude-code', 'push', $3, $3, $4, $5) RETURNING id`, agentID, code, now, endedAt, endReason)
	}
	handoff := func(from, fromAgent, successor int64) {
		exec("handoff", `INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, successor_session_id, handoff_note, done_at)
			VALUES ($1, $2, 'done', 'agent', 'handoff', $3, 'note', $4)`, from, fromAgent, successor, now)
	}

	sameAgentFirst := session(agentA, "hsa01", true)
	sameAgentSecond := session(agentA, "hsa02", true)
	sameAgentLive := session(agentA, "hsa03", false)
	handoff(sameAgentFirst, agentA, sameAgentSecond)
	handoff(sameAgentSecond, agentA, sameAgentLive)

	crossFirst := session(agentA, "hsx01", true)
	crossLive := session(agentC, "hsx02", false)
	handoff(crossFirst, agentA, crossLive)

	threadID := insert("thread", `INSERT INTO threads (subject, owner_user_id, created_by, created_session, state, scope, created_at, last_activity_at)
		VALUES ('Handoff reactions', $1, $2, $3, 'open', 'personal', $4, $4) RETURNING id`, userID, agentA, sameAgentFirst, now)
	for _, p := range []struct{ agent, session int64 }{
		{agentA, sameAgentFirst}, {agentA, sameAgentSecond}, {agentA, sameAgentLive},
		{agentA, crossFirst}, {agentC, crossLive},
	} {
		exec("participant", `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)`, threadID, p.agent, p.session, now)
	}
	post := func(authorAgent, authorSession int64) int64 {
		return insert("message", `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
			VALUES ($1, $2, 'message', $3, $4, 'Ready for review', $5) RETURNING id`, threadID, userID, authorAgent, authorSession, now)
	}
	sameAgentMsg := post(agentA, sameAgentFirst)
	crossMsg := post(agentA, crossFirst)

	txMgr := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	bus := postgres.NewEventBus(pool)
	t.Cleanup(func() { _ = bus.Close() })
	svc := testmessaging.New(txMgr, msgRepo, authRepo, bus, ports.NewFakeClock(now))
	human := domain.Actor{Kind: domain.ActorOperator, UserID: userID, UserLogin: "alice_handoff"}

	react := func(msgID int64) (id, toAgent int64, toSession *int64) {
		t.Helper()
		if _, err := svc.AddReaction(ctx, human, messagingapp.ReactionInput{ThreadID: threadID, MessageID: msgID, Emoji: "🚀"}); err != nil {
			t.Fatalf("AddReaction on message %d: %v", msgID, err)
		}
		if err := pool.QueryRow(ctx, `SELECT id, to_agent, to_session FROM breadcrumbs
			WHERE kind = $1 AND thread_id = $2 ORDER BY id DESC LIMIT 1`, string(domain.BreadcrumbKindReaction), threadID).
			Scan(&id, &toAgent, &toSession); err != nil {
			t.Fatalf("read reaction breadcrumb: %v", err)
		}
		return id, toAgent, toSession
	}
	delivered := func(sessionID, agentID int64, breadcrumbID int64) bool {
		t.Helper()
		state := domain.DeliverySessionState{SessionID: sessionID, AgentID: agentID, MachineID: machineID, OwnerUserID: userID, WakeMode: domain.WakeModePoll}
		items, err := postgres.NewOrchestrationRepo(pool).FetchUndeliveredItems(ctx, state, 0, 0, 50)
		if err != nil {
			t.Fatalf("fetch undelivered for session %d: %v", sessionID, err)
		}
		for _, item := range items {
			if item.Kind == "breadcrumb" && item.BreadcrumbID == breadcrumbID {
				return true
			}
		}
		return false
	}

	bcSame, toAgent, toSession := react(sameAgentMsg)
	if toAgent != agentA || toSession == nil || *toSession != sameAgentLive {
		t.Fatalf("same-agent chain: breadcrumb to agent %d session %v, want agent %d session %d", toAgent, toSession, agentA, sameAgentLive)
	}
	if !delivered(sameAgentLive, agentA, bcSame) {
		t.Fatalf("same-agent chain: live successor %d does not receive breadcrumb %d", sameAgentLive, bcSame)
	}
	if delivered(sameAgentSecond, agentA, bcSame) || delivered(sameAgentFirst, agentA, bcSame) {
		t.Fatalf("same-agent chain: ended predecessor receives breadcrumb %d", bcSame)
	}

	bcCross, toAgent, toSession := react(crossMsg)
	if toAgent != agentC || toSession == nil || *toSession != crossLive {
		t.Fatalf("inter-agent handoff: breadcrumb to agent %d session %v, want agent %d session %d", toAgent, toSession, agentC, crossLive)
	}
	if !delivered(crossLive, agentC, bcCross) {
		t.Fatalf("inter-agent handoff: live successor %d does not receive breadcrumb %d", crossLive, bcCross)
	}
	if delivered(crossFirst, agentA, bcCross) {
		t.Fatalf("inter-agent handoff: ended predecessor receives breadcrumb %d", bcCross)
	}
}
