package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

// TestDeliveryCursorLockLetsASessionBeNamed checks #2188: an open cursor advance
// does not block the rows that name its session, so a reaction cannot deadlock
// with a batch of acknowledgements, and two advances still wait for each other.
// A short lock_timeout turns a wait into an error.
func TestDeliveryCursorLockLetsASessionBeNamed(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	sessions := postgres.NewSessionRepo(pool)
	orch := postgres.NewOrchestrationRepo(pool)
	messaging := postgres.NewMessagingRepo(pool)
	tx := postgres.NewTxManager(pool)

	owner, err := postgres.NewAuthRepo(pool).CreateUser(ctx, domain.User{Login: "lock_owner", DisplayName: "Owner", Email: "owner@example.test", State: "active"})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	mach, err := postgres.NewMachineRepo(pool).CreateMachine(ctx, domain.Machine{OwnerUserID: owner.ID, Name: "lock-1", Kind: "machine", CreatedAt: now})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	newSession := func(role, code string) domain.Session {
		t.Helper()
		agent, err := sessions.GetOrCreateAgent(ctx, mach.ID, "gemini", role, "agora", now)
		if err != nil {
			t.Fatalf("create agent: %v", err)
		}
		sess, err := sessions.CreateSession(ctx, domain.Session{AgentID: agent.ID, Code: code, Adapter: "gemini", WakeMode: "poll", StartedAt: now})
		if err != nil {
			t.Fatalf("create session: %v", err)
		}
		return sess
	}
	// The author comes first: a batch takes its sessions in ascending id.
	author, reactor := newSession("author", "abcde"), newSession("reactor", "fghjk")
	var threadID, messageID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, owner_user_id, created_by, state, scope)
		VALUES ('Thread', $1, $2, 'open', 'personal') RETURNING id
	`, owner.ID, author.AgentID).Scan(&threadID); err != nil {
		t.Fatalf("create thread: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content)
		VALUES ($1, $2, 'message', $3, $4, 'hello') RETURNING id
	`, threadID, owner.ID, author.AgentID, author.ID).Scan(&messageID); err != nil {
		t.Fatalf("write message: %v", err)
	}

	// transaction runs fn in its own transaction, apart from any already open.
	transaction := func(fn func(context.Context) error) error {
		return tx.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := postgres.QuerierFromContext(txCtx, pool).Exec(txCtx, `SET LOCAL lock_timeout = '2s'`); err != nil {
				return err
			}
			return fn(txCtx)
		})
	}
	advance := func(txCtx context.Context, sessionID, cursor int64) (int64, error) {
		got, _, err := orch.AdvanceDeliveryCursor(txCtx, sessionID, cursor, 0, domain.WakeModePoll, now)
		return got, err
	}
	breadcrumb := func(txCtx context.Context) error {
		_, err := messaging.CreateBreadcrumb(txCtx, domain.Breadcrumb{
			ToAgent: author.AgentID, ToSession: &author.ID, ThreadID: &threadID,
			Kind: domain.BreadcrumbKindReaction, Line: "reacted", FromAgent: &reactor.AgentID, CreatedAt: now,
		})
		return err
	}

	// A batch holds the author while a reaction holds the reactor; each then
	// asks for the other's session, and both commit.
	err = transaction(func(batch context.Context) error {
		if _, err := advance(batch, author.ID, messageID); err != nil {
			return err
		}
		return transaction(func(reaction context.Context) error {
			if _, _, err := messaging.AddReaction(reaction, domain.Reaction{
				MessageID: messageID, ThreadID: threadID, AgentID: reactor.AgentID, SessionID: &reactor.ID, Emoji: "👍", CreatedAt: now,
			}); err != nil {
				return err
			}
			if _, err := advance(batch, reactor.ID, messageID); err != nil {
				return err
			}
			return breadcrumb(reaction)
		})
	})
	if err != nil {
		t.Fatalf("reaction during a batch: %v", err)
	}

	// Two advances of one session still wait for each other.
	err = transaction(func(first context.Context) error {
		if _, err := advance(first, author.ID, messageID+10); err != nil {
			return err
		}
		second := transaction(func(other context.Context) error {
			_, err := advance(other, author.ID, messageID)
			return err
		})
		var pgErr *pgconn.PgError
		if !errors.As(second, &pgErr) || pgErr.Code != "55P03" {
			t.Errorf("second advance: %v, want a lock timeout", second)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("first advance: %v", err)
	}
	if got, err := advance(ctx, author.ID, messageID); err != nil || got != messageID+10 {
		t.Fatalf("cursor = %d (%v), want %d: it never goes back", got, err, messageID+10)
	}
}
