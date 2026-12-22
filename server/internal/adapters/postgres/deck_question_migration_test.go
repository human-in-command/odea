package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestDeckQuestionMigration000077 upgrades a populated database: the decks and blocks
// delivered before keep NULL, a question or a recommendation can then be stored and
// read back, a question out of 1..120 characters and a recommendation under 1 are
// refused, and running the migration again changes nothing.
func TestDeckQuestionMigration000077(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000077_")); err != nil {
		t.Fatalf("migrate pre-000077: %v", err)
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
	seed(&deckID, `INSERT INTO decks (thread_id, title, owner_agent, nature) VALUES ($1, 'Deck', $2, 'read') RETURNING id`, threadID, agentID)
	seed(&blockID, `INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, version, created_by, owner_agent, updated_by, created_at, updated_at)
		VALUES ($1, $2, 1, 1, 'text', 'Body', NULL, 1, $3, $3, $3, now(), now()) RETURNING id`, deckID, threadID, agentID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000077: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000077_deck_question_block_recommended.sql")
	if err != nil {
		t.Fatalf("read 000077: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000077: %v", err)
	}

	var question *string
	var recommended *int
	if err := pool.QueryRow(ctx, `SELECT question FROM decks WHERE id = $1`, deckID).Scan(&question); err != nil || question != nil {
		t.Fatalf("a deck delivered before keeps no question: %v, err %v", question, err)
	}
	if err := pool.QueryRow(ctx, `SELECT recommended FROM blocks WHERE id = $1`, blockID).Scan(&recommended); err != nil || recommended != nil {
		t.Fatalf("a block delivered before keeps no recommendation: %v, err %v", recommended, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE decks SET question = 'Which one?' WHERE id = $1`, deckID); err != nil {
		t.Fatalf("store question: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE blocks SET recommended = 2 WHERE id = $1`, blockID); err != nil {
		t.Fatalf("store recommendation: %v", err)
	}
	refused := []struct {
		name, query string
		id          int64
	}{
		{"empty question", `UPDATE decks SET question = '' WHERE id = $1`, deckID},
		{"long question", `UPDATE decks SET question = repeat('a', 121) WHERE id = $1`, deckID},
		{"zero recommended", `UPDATE blocks SET recommended = 0 WHERE id = $1`, blockID},
		{"negative recommended", `UPDATE blocks SET recommended = -1 WHERE id = $1`, blockID},
	}
	for _, c := range refused {
		if _, err := pool.Exec(ctx, c.query, c.id); err == nil {
			t.Errorf("%s accepted, want a check violation", c.name)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE decks SET question = repeat('é', 120) WHERE id = $1`, deckID); err != nil {
		t.Fatalf("120 characters must be accepted: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("second migrate run: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT recommended FROM blocks WHERE id = $1`, blockID).Scan(&recommended); err != nil || recommended == nil || *recommended != 2 {
		t.Fatalf("recommendation after re-run = %v, err %v", recommended, err)
	}
}
