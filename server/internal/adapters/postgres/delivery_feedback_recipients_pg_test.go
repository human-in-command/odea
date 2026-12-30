package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestFeedbackRecipientsDeliveryAndPendingCountAgreePG17(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	sessions := postgres.NewSessionRepo(pool)
	orch := postgres.NewOrchestrationRepo(pool)
	user, err := postgres.NewAuthRepo(pool).CreateUser(ctx, domain.User{
		Login: "feedback_owner", DisplayName: "Owner", Email: "feedback@example.test", State: "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	machine, err := postgres.NewMachineRepo(pool).CreateMachine(ctx, domain.Machine{
		OwnerUserID: user.ID, Name: "host-feedback", Kind: "machine", CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	agent, err := sessions.GetOrCreateAgent(ctx, machine.ID, "claude-code", "author", "agora", now)
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	var threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (owner_user_id, subject, created_by, scope, state, created_at)
		VALUES ($1, 'Feedback thread', $2, 'personal', 'open', $3) RETURNING id
	`, user.ID, agent.ID, now).Scan(&threadID); err != nil {
		t.Fatalf("insert thread: %v", err)
	}
	newSession := func(code string) domain.Session {
		session, err := sessions.CreateSession(ctx, domain.Session{
			AgentID: agent.ID, Code: code, Adapter: "claude-code", WakeMode: "push", StartedAt: now,
		})
		if err != nil {
			t.Fatalf("create session: %v", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')
		`, threadID, agent.ID, session.ID); err != nil {
			t.Fatalf("insert participant: %v", err)
		}
		return session
	}
	named, other, replaced, successor := newSession("fb001"), newSession("fb002"), newSession("fb003"), newSession("fb004")
	if _, err := pool.Exec(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, handoff_note, successor_session_id, requested_at, done_at)
		VALUES ($1, $2, 'done', 'operator', 'owner', 'note', $3, $4, $4)
	`, replaced.ID, agent.ID, successor.ID, now); err != nil {
		t.Fatalf("insert handoff: %v", err)
	}

	post := func(recipients []domain.FeedbackRecipient) int64 {
		event, raw, err := domain.EncodeEventFields(domain.DocumentEvent{
			Actor: domain.HumanEventActor("Alice"), Title: "Spec", Feedback: true, Recipients: recipients,
		})
		if err != nil {
			t.Fatalf("encode: %v", err)
		}
		id, err := orch.PostThreadSystemMessage(ctx, threadID, "Alice sent feedback", event, raw, now)
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		return id
	}
	expect := func(session domain.Session, want int) {
		items, err := orch.FetchUndeliveredItems(ctx, domain.DeliverySessionState{SessionID: session.ID, AgentID: agent.ID}, 0, 0, 100)
		if err != nil {
			t.Fatalf("fetch %s: %v", session.Code, err)
		}
		pending, err := sessions.CountInboxPending(ctx, agent.ID, session.ID, now.Add(-time.Hour))
		if err != nil {
			t.Fatalf("count %s: %v", session.Code, err)
		}
		if len(items) != want || pending != want {
			t.Errorf("%s: delivered %d, pending %d, want %d", session.Code, len(items), pending, want)
		}
	}

	post([]domain.FeedbackRecipient{{AgentID: agent.ID, SessionID: named.ID}, {AgentID: agent.ID, SessionID: replaced.ID}})
	expect(named, 1)
	expect(successor, 1)
	expect(other, 0)

	post(nil)
	expect(named, 2)
	expect(other, 2)
}
