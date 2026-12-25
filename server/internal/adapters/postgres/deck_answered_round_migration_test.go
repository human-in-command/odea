package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestDeckAnsweredRoundMigration000093(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000093_")); err != nil {
		t.Fatalf("migrate pre-000093: %v", err)
	}
	var userID, machineID, agentID, threadID int64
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
	deck := func(state string) (id int64) {
		t.Helper()
		seed(&id, `INSERT INTO decks (thread_id, title, owner_agent, state, round) VALUES ($1, 'Deck', $2, $3, 2) RETURNING id`, threadID, agentID, state)
		return id
	}
	sent, filed, waiting := deck("reviewed"), deck("reviewed"), deck("ready")
	file := func(deckID int64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO deck_reads (user_id, deck_id, seen_at, filed_at) VALUES ($1, $2, now(), now())`, userID, deckID); err != nil {
			t.Fatalf("file: %v", err)
		}
	}
	file(filed)
	draft := func(ready, reviewed string) int64 {
		t.Helper()
		id := deck("draft")
		if _, err := pool.Exec(ctx, `UPDATE decks SET ready_at = $2::timestamptz, reviewed_at = $3::timestamptz WHERE id = $1`, id, ready, reviewed); err != nil {
			t.Fatalf("date the draft: %v", err)
		}
		return id
	}
	sentThenDraft := draft("2026-01-01", "2026-01-02")
	unsentThenDraft := draft("2026-01-02", "2026-01-01")

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000093: %v", err)
	}
	file(sent)
	body, err := fs.ReadFile(migrations.FS, "000093_deck_answered_round.sql")
	if err != nil {
		t.Fatalf("read 000093: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000093: %v", err)
	}

	answered, err := postgres.NewContentRepo(pool).AnsweredDecks(ctx, []int64{sent, filed, waiting, sentThenDraft, unsentThenDraft})
	if err != nil {
		t.Fatalf("read the answers: %v", err)
	}
	if !answered[sent] || answered[filed] || answered[waiting] || !answered[sentThenDraft] || answered[unsentThenDraft] {
		t.Fatalf("answered = %v, want only decks %d and %d", answered, sent, sentThenDraft)
	}
}
