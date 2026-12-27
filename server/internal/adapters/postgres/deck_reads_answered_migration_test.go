package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestDeckReadsAnsweredMigration000107(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000107_")); err != nil {
		t.Fatalf("migrate pre-000107: %v", err)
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
	threadID := seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Decks', $1, $2, 'personal') RETURNING id`, userID, agentID)
	deckID := seed(`INSERT INTO decks (thread_id, title, owner_agent, state, round, answered_round) VALUES ($1, 'Deck', $2, 'reviewed', 1, 1) RETURNING id`, threadID, agentID)
	if _, err := pool.Exec(ctx, `INSERT INTO deck_reads (user_id, deck_id, seen_at, filed_at) VALUES ($1, $2, now(), now())`, userID, deckID); err != nil {
		t.Fatalf("seed a reading: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000107: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000107_deck_reads_answered.sql")
	if err != nil {
		t.Fatalf("read 000107: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000107: %v", err)
	}
	var round *int
	var answeredAt *time.Time
	if err := pool.QueryRow(ctx, `SELECT answered_round, answered_at FROM deck_reads WHERE user_id = $1 AND deck_id = $2`, userID, deckID).Scan(&round, &answeredAt); err != nil {
		t.Fatalf("read the reading: %v", err)
	}
	if round != nil || answeredAt != nil {
		t.Fatalf("a reading written before 000107 names an answer: %v %v", round, answeredAt)
	}
	if _, err := pool.Exec(ctx, `UPDATE deck_reads SET answered_round = 0`); err == nil {
		t.Fatal("round 0 was accepted")
	}
}
