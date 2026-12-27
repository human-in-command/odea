package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestEachDeckKeepsItsOwnSendsAcrossItsThreads(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	seed := func(query string, args ...any) (id int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}
	userID := seed(`INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	newThread := func(subject string) int64 {
		t.Helper()
		return seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ($1, $2, $3, 'personal') RETURNING id`, subject, userID, agentID)
	}
	origin, other := newThread("Origin"), newThread("Elsewhere")

	repo := postgres.NewContentRepo(pool)
	now := time.Now().UTC()
	newDeck := func(title string) int64 {
		t.Helper()
		deck, err := repo.CreateDeck(ctx, domain.Deck{ThreadID: origin, Title: title, OwnerAgent: agentID, Nature: "read"}, false, "", now)
		if err != nil {
			t.Fatalf("create deck: %v", err)
		}
		return deck.ID
	}
	shared, alone := newDeck("Shared"), newDeck("Alone")
	if _, err := pool.Exec(ctx, `INSERT INTO deck_threads (deck_id, thread_id, is_origin, access_mode, attached_at, attached_by_agent)
		VALUES ($1, $2, FALSE, 'edit', $3, $4)`, shared, other, now, agentID); err != nil {
		t.Fatalf("attach: %v", err)
	}
	sent := func(threadID, deckID int64, round int) {
		t.Helper()
		seed(`INSERT INTO messages (thread_id, owner_user_id, kind, content, event, event_data)
			VALUES ($1, $2, 'system', 'sent', 'document', $3::jsonb) RETURNING id`,
			threadID, userID, fmt.Sprintf(`{"document_id": %d, "deck": true, "feedback": true, "round": %d}`, deckID, round))
	}
	sent(origin, shared, 1)
	sent(origin, alone, 2)
	sent(other, shared, 3)

	sends, err := repo.ListDeckSends(ctx, []int64{shared, alone})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for deckID, want := range map[int64][]int{shared: {1, 3}, alone: {2}} {
		var rounds []int
		for _, send := range sends[deckID] {
			rounds = append(rounds, send.Round)
		}
		if fmt.Sprint(rounds) != fmt.Sprint(want) {
			t.Errorf("deck %d: rounds %v, want %v", deckID, rounds, want)
		}
	}
}
