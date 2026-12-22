package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestMemoryRecallRepoPinnedDocuments(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)

	user, err := postgres.NewAuthRepo(pool).CreateUser(ctx, domain.User{
		Login: "alice_recall", DisplayName: "Alice", Email: "alice@example.test", State: "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	machine, err := postgres.NewMachineRepo(pool).CreateMachine(ctx, domain.Machine{
		OwnerUserID: user.ID, Name: "host-recall", Kind: "machine", CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	agent, err := postgres.NewSessionRepo(pool).GetOrCreateAgent(ctx, machine.ID, "claude", "agent-recall", "repo", now)
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	var threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id)
		VALUES ('Recall', $1, 'personal', $2) RETURNING id`, agent.ID, user.ID).Scan(&threadID); err != nil {
		t.Fatalf("insert thread: %v", err)
	}
	for _, deck := range []struct {
		title, state string
		round        int
	}{
		{"first draft", "draft", 1},
		{"revised draft", "draft", 2},
		{"published", "published", 1},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO decks (thread_id, title, owner_agent, nature, state, round, pinned_at, pinned_by)
			VALUES ($1, $2, $3, 'read', $4, $5, $6, 'alice')`,
			threadID, deck.title, agent.ID, deck.state, deck.round, now); err != nil {
			t.Fatalf("insert deck %q: %v", deck.title, err)
		}
	}

	repo := postgres.NewMemoryRecallRepo(pool)
	for name, tc := range map[string]struct {
		actor domain.Actor
		want  []string
	}{
		"human":   {domain.Actor{Kind: domain.ActorOperator, UserID: user.ID}, []string{"published", "revised draft"}},
		"session": {domain.Actor{UserID: user.ID, AgentID: agent.ID}, []string{"first draft", "published", "revised draft"}},
	} {
		docs, err := repo.PinnedDocuments(ctx, tc.actor, threadID)
		if err != nil {
			t.Fatalf("%s: pinned documents: %v", name, err)
		}
		var titles []string
		for _, d := range docs {
			titles = append(titles, d.Title)
		}
		slices.Sort(titles)
		if !slices.Equal(titles, tc.want) {
			t.Errorf("%s sees %v, want %v", name, titles, tc.want)
		}
	}
}
