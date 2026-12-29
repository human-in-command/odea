package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestPanelProgressMigration000127(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000127_")); err != nil {
		t.Fatalf("migrate pre-000127: %v", err)
	}
	var userID, machineID, agentID, sessionID, threadID, deckID, blockID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	seed(&sessionID, `INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 'aaaaa', 'cli', 'poll') RETURNING id`, agentID)
	seed(&threadID, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Decks', $1, $2, 'personal') RETURNING id`, userID, agentID)
	seed(&deckID, `INSERT INTO decks (thread_id, title, owner_agent, nature) VALUES ($1, 'Deck', $2, 'read') RETURNING id`, threadID, agentID)
	seed(&blockID, `INSERT INTO blocks (deck_id, thread_id, position, round, type, content, status, version, created_by, owner_agent, updated_by, created_at, updated_at)
		VALUES ($1, $2, 1, 1, 'text', 'Body', NULL, 1, $3, $3, $3, now(), now()) RETURNING id`, deckID, threadID, agentID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000127: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000127_panel_progress.sql")
	if err != nil {
		t.Fatalf("read 000127: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000127: %v", err)
	}

	var unclaimed bool
	if err := pool.QueryRow(ctx, `SELECT writer_session IS NULL AND writing_since IS NULL AND announced_at IS NULL FROM blocks WHERE id = $1`, blockID).Scan(&unclaimed); err != nil || !unclaimed {
		t.Fatalf("a block delivered before reads as written: %v, err %v", unclaimed, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE blocks SET writer_session = $1, writing_since = now(), announced_at = now() WHERE id = $2`, sessionID, blockID); err != nil {
		t.Fatalf("store a claim: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE blocks SET writer_session = $1 WHERE id = $2`, sessionID+1000, blockID); err == nil {
		t.Error("a writer that is no session was accepted")
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("second migrate run: %v", err)
	}
}
