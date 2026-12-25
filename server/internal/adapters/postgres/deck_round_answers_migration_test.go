package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestDeckRoundAnswersMigration000094(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000094_")); err != nil {
		t.Fatalf("migrate pre-000094: %v", err)
	}
	var userID, machineID, agentID, threadID, deckID, blockID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	seed(&threadID, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Decks', $1, $2, 'personal') RETURNING id`, userID, agentID)
	seed(&deckID, `INSERT INTO decks (thread_id, title, owner_agent, state, round) VALUES ($1, 'Deck', $2, 'ready', 1) RETURNING id`, threadID, agentID)
	seed(&blockID, `INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, owner_agent, updated_by)
		VALUES ($1, $2, 1, 'text', 'A', 'kept', 1, $3, $3, $3) RETURNING id`, deckID, threadID, agentID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000094: %v", err)
	}
	repo := postgres.NewContentRepo(pool)
	changed := "to_redo"
	answer := domain.DeckRoundAnswer{DeckID: deckID, Round: 1, BlockID: blockID, ByAgent: agentID, Status: &changed, At: time.Now().UTC()}
	if err := repo.SaveRoundAnswer(ctx, answer); err != nil {
		t.Fatalf("save: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000094_deck_round_answers.sql")
	if err != nil {
		t.Fatalf("read 000094: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000094: %v", err)
	}

	var current, saved string
	if err := pool.QueryRow(ctx, `SELECT b.status, a.status FROM blocks b
		JOIN deck_round_answers a ON a.block_id = b.id WHERE b.id = $1`, blockID).Scan(&current, &saved); err != nil {
		t.Fatalf("read: %v", err)
	}
	if current != "kept" || saved != changed {
		t.Fatalf("current = %q, version 1 = %q", current, saved)
	}
}
