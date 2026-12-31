package app_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	messagingapp "odea/server/internal/app/messaging"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testorchestration"
)

// TestLostDeclarationReplyKeepsRoleAndThreadsPG17 runs, on real PostgreSQL 17: a
// declaration whose reply is lost, the closing of that session, a message that
// wakes it, and the same conversation declaring again with the same secret.
func TestLostDeclarationReplyKeepsRoleAndThreadsPG17(t *testing.T) {
	pool := startWorkerTestPostgres(t)
	ctx := context.Background()

	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	tx := postgres.NewTxManager(pool)
	bus := &fakeEventBus{}

	authRepo := postgres.NewAuthRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)

	msgSvc := newTestMessagingService(tx, msgRepo, authRepo, bus, clk)
	orchSvc := testorchestration.New(tx, orchRepo, machRepo, sessRepo, msgSvc, bus, clk)
	handoffSvc := testorchestration.NewHandoff(tx, orchRepo, sessRepo, msgSvc, bus, clk, orchSvc)
	orchSvc.SetEphemeralStore(postgres.NewEphemeralStore(pool, clk))
	orchSvc.ToolAccounts().SetEphemeralStore(postgres.NewEphemeralStore(pool, clk))
	handoffSvc.SetEphemeralStore(postgres.NewEphemeralStore(pool, clk))
	orchSvc.SetLogger(slog.New(slog.NewJSONHandler(io.Discard, nil)))
	orchSvc.ToolAccounts().SetLogger(slog.New(slog.NewJSONHandler(io.Discard, nil)))
	handoffSvc.SetLogger(slog.New(slog.NewJSONHandler(io.Discard, nil)))
	msgSvc.SetHibernatedHandoffWaker(handoffSvc)
	sessSvc := sessionapp.NewService(tx, sessionapp.Stores{
		Lifecycle: sessRepo, Bindings: sessRepo, Queries: sessRepo,
		Secrets: postgres.NewSessionSecretRepo(pool),
	}, nil, clk, "test")
	sessSvc.SetSpawnAttacher(orchSvc)

	var ownerID, machineID, humanAgentID, accountID int64
	seed := func(dst *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dst); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	seed(&ownerID, `
		INSERT INTO users (login, display_name, email, platform_admin, warm_hibernate_enabled, warm_hibernate_idle_minutes, warm_hibernate_context_min)
		VALUES ('lost_reply', 'Lost Reply', 'lost_reply@example.test', TRUE, TRUE, 45, 50000) RETURNING id`)
	seed(&machineID, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator)
		VALUES ($1, 'lost-reply-host', 'machine', TRUE) RETURNING id`, ownerID)
	seed(&humanAgentID, `
		INSERT INTO agents (machine_id, agent_type, name, repo, user_id)
		VALUES ($1, 'human', 'lost_reply', '', $2) RETURNING id`, machineID, ownerID)
	seed(&accountID, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key)
		VALUES ($1, 'anthropic', 'Claude', 'subscription', 'anthropic:lost-reply') RETURNING id`, ownerID)
	var installationID int64
	seed(&installationID, `
		INSERT INTO installations (machine_id, tool, version, compat_status)
		VALUES ($1, 'claude-code', '1.0.0', 'supported') RETURNING id`, machineID)
	if _, err := pool.Exec(ctx, `
		INSERT INTO installation_accounts (installation_id, tool_account_id, is_default)
		VALUES ($1, $2, TRUE)`, installationID, accountID); err != nil {
		t.Fatalf("seed installation_account: %v", err)
	}

	actor := domain.Actor{Kind: domain.ActorMachine, UserID: ownerID, MachineID: machineID, MachineName: "lost-reply-host"}
	in := sessionapp.DeclareSessionInput{
		AgentType: "claude-code", Repo: "example/repo", SessionKey: "conversation-1",
		SecretHash: proofHashA,
	}

	// The first declaration, with a role; its reply never reaches the connector.
	first := in
	first.Role = "lead"
	lost, err := sessSvc.DeclareSession(ctx, actor, first)
	if err != nil {
		t.Fatalf("first declaration: %v", err)
	}
	var threadID int64
	seed(&threadID, `
		INSERT INTO threads (subject, created_by, created_session, created_at, state, last_activity_at, scope, owner_user_id)
		VALUES ('Lost reply', $1, $2, $3, 'open', $3, 'personal', $4) RETURNING id`,
		lost.Session.AgentID, lost.Session.ID, now, ownerID)
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'creator', $4), ($1, $5, NULL, 'member', $4)`,
		threadID, lost.Session.AgentID, lost.Session.ID, now, humanAgentID); err != nil {
		t.Fatalf("seed participants: %v", err)
	}

	// The session is closed and sleeps in its handoff; a human message wakes it.
	clk.Advance(time.Hour)
	if _, err := pool.Exec(ctx, `UPDATE sessions SET ended_at = $2, end_reason = 'detached', cwd = '/work/example-repo' WHERE id = $1`,
		lost.Session.ID, clk.Now()); err != nil {
		t.Fatalf("close session: %v", err)
	}
	var handoffID int64
	seed(&handoffID, `
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle,
			owner_user_id, parameters, handoff_note, trigger_kind, deposited_at)
		VALUES ($1, $2, 'hibernated', 'operator', 'lost_reply@odea',
			$3, '{"tool":"claude-code","depth":1}'::jsonb, 'Lost reply test.', 'hibernate', $4) RETURNING id`,
		lost.Session.ID, lost.Session.AgentID, ownerID, clk.Now())
	human := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, UserLogin: "lost_reply"}
	if _, err := msgSvc.PostMessage(ctx, human, messagingapp.PostMessageInput{ThreadID: threadID, Content: "Back to work."}); err != nil {
		t.Fatalf("human message: %v", err)
	}
	var actionID int64
	seed(&actionID, `
		SELECT id FROM actions WHERE type = 'odea/host.session.spawn' AND parameters->>'handoff_id' = $1
		ORDER BY id DESC LIMIT 1`, fmt.Sprint(handoffID))

	// The same conversation declares again, with the secret it never saw confirmed.
	again := in
	again.ActionID = &actionID
	res, err := sessSvc.DeclareSession(ctx, actor, again)
	if err != nil {
		t.Fatalf("second declaration: %v", err)
	}
	if res.Outcome != "resumed" || res.Session.ID == lost.Session.ID {
		t.Fatalf("second declaration = %s, session %d; want a resumption of %d", res.Outcome, res.Session.ID, lost.Session.ID)
	}
	var sessionRole, threadRole string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(role, '') FROM sessions WHERE id = $1`, res.Session.ID).Scan(&sessionRole); err != nil {
		t.Fatalf("read role: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT role FROM thread_participants WHERE thread_id = $1 AND session_id = $2`,
		threadID, res.Session.ID).Scan(&threadRole); err != nil {
		t.Fatalf("the resumed session is not in its thread: %v", err)
	}
	if sessionRole != "lead" || threadRole != "creator" {
		t.Fatalf("role = %q, in the thread %q; want lead and creator", sessionRole, threadRole)
	}
}
