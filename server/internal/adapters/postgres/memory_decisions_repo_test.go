package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

func TestMemoryDecisionsRepo(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)

	user, err := postgres.NewAuthRepo(pool).CreateUser(ctx, domain.User{
		Login: "alice_memory", DisplayName: "Alice", Email: "alice@example.test", State: "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	machine, err := postgres.NewMachineRepo(pool).CreateMachine(ctx, domain.Machine{
		OwnerUserID: user.ID, Name: "host-memory", Kind: "machine", CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	sessions := postgres.NewSessionRepo(pool)
	agent, err := sessions.GetOrCreateAgent(ctx, machine.ID, "claude", "agent-memory", "repo", now)
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	session, err := sessions.CreateSession(ctx, domain.Session{
		AgentID: agent.ID, Code: "mem11", Adapter: "claude", WakeMode: "poll", StartedAt: now,
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	var threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id)
		VALUES ('Memory', $1, 'personal', $2) RETURNING id`, agent.ID, user.ID).Scan(&threadID); err != nil {
		t.Fatalf("insert thread: %v", err)
	}
	card := func(answeredAt, withdrawnAt *time.Time) int64 {
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content,
			                      options, answer_options, answer_text, answered_at, withdrawn_at)
			VALUES ($1, $2, 'request', $3, $4, 'Which store?', '["postgres","sqlite"]', '[0]', 'for now', $5, $6)
			RETURNING id`, threadID, user.ID, agent.ID, session.ID, answeredAt, withdrawnAt).Scan(&id); err != nil {
			t.Fatalf("insert card: %v", err)
		}
		return id
	}
	answered := now.Add(time.Hour)
	answeredID := card(&answered, nil)
	card(nil, &answered) // closed without an answer
	for i := range 60 {
		if _, err := pool.Exec(ctx, `
			INSERT INTO decisions (thread_id, kind, text, created_at) VALUES ($1, 'decision', 'line', $2)`,
			threadID, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatalf("insert register line: %v", err)
		}
	}

	repo := postgres.NewMemoryDecisionsRepo(pool, domain.SecretKeyRing{})
	filter := memoryports.DecisionFilter{ViewerUserID: user.ID, ViewerAgentID: agent.ID, Limit: 1}
	first, err := repo.ListDecisionRecords(ctx, filter)
	if err != nil {
		t.Fatalf("list decisions: %v", err)
	}
	if len(first) != 1 || first[0].Card == nil || first[0].Card.MessageID != answeredID {
		t.Fatalf("want the answered card first, got %+v", first)
	}
	if got := first[0].Card; len(got.Options) != 2 || len(got.AnswerOptions) != 1 || got.AnswerText != "for now" {
		t.Errorf("unexpected card: %+v", got)
	}
	if first[0].PosterUserID != user.ID || first[0].Project.MachineID != machine.ID {
		t.Errorf("unexpected poster: %+v", first[0])
	}
	filter.Limit = 100
	filter.After = &memoryports.DecisionKey{At: answered, ID: answeredID, Source: domain.MemoryDecisionSourceCard}
	rest, err := repo.ListDecisionRecords(ctx, filter)
	if err != nil {
		t.Fatalf("list the rest: %v", err)
	}
	if len(rest) != 60 {
		t.Errorf("want the 60 register lines after the card, got %d", len(rest))
	}
	for word, want := range map[string]int{"sqlite": 0, "postgres": 1, "store": 1} {
		filter.After, filter.Terms = nil, []domain.MemorySearchTerm{{Words: []string{word}}}
		if got, err := repo.ListDecisionRecords(ctx, filter); err != nil || len(got) != want {
			t.Errorf("search %q: got %d records, err %v, want %d", word, len(got), err, want)
		}
	}
	filter.Terms = nil
	filter.ViewerUserID, filter.ViewerAgentID, filter.After = user.ID+1000, 0, nil
	if other, err := repo.ListDecisionRecords(ctx, filter); err != nil || len(other) != 0 {
		t.Errorf("another user: got %d records, err %v", len(other), err)
	}
	if _, err := repo.Projects(ctx, user.ID); err != nil {
		t.Errorf("projects: %v", err)
	}

	cursor, err := postgres.NewMessagingRepo(pool).RecentThreadDecisionsCursor(ctx, threadID, 50)
	if err != nil {
		t.Fatalf("recent cursor: %v", err)
	}
	lines, err := postgres.NewMessagingRepo(pool).ListThreadDecisionRows(ctx, threadID, cursor, 60)
	if err != nil || len(lines) != 50 {
		t.Errorf("want the 50 latest lines, got %d, err %v", len(lines), err)
	}
}
