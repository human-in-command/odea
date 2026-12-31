package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

func TestDeckTitleSearchMarksMigration000157(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000157_")); err != nil {
		t.Fatalf("migrate pre-000157: %v", err)
	}
	var deckID int64
	if err := pool.QueryRow(ctx, `
		WITH owner AS (
			INSERT INTO users (login, display_name, email, platform_admin, created_at)
			VALUES ('alice_titles', 'Alice', 'alice-titles@example.test', TRUE, now()) RETURNING id
		), machine AS (
			INSERT INTO machines (owner_user_id, name, kind, created_at)
			SELECT id, 'titlebox', 'machine', now() FROM owner RETURNING id
		), agent AS (
			INSERT INTO agents (machine_id, name, agent_type, repo)
			SELECT id, 'title-worker', 'claude-code', 'perso/odea' FROM machine RETURNING id
		), thread AS (
			INSERT INTO threads (subject, created_by, scope, owner_user_id)
			SELECT 'Older thread', agent.id, 'personal', owner.id FROM agent, owner RETURNING id
		)
		INSERT INTO decks (thread_id, title, owner_agent, state)
		SELECT thread.id, 'Older deck', agent.id, 'ready' FROM thread, agent RETURNING id
	`).Scan(&deckID); err != nil {
		t.Fatalf("seed deck: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000157: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000157_deck_title_search_marks.sql")
	if err != nil {
		t.Fatalf("read 000157: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000157: %v", err)
	}

	var (
		marksType string
		indexed   bool
		title     string
		unmarked  bool
	)
	if err := pool.QueryRow(ctx, `
		SELECT c.udt_name,
		       EXISTS (SELECT 1 FROM pg_indexes i WHERE i.schemaname = current_schema() AND i.tablename = 'decks' AND i.indexname = 'ix_decks_search_marks'),
		       d.title, d.search_marks IS NULL
		FROM information_schema.columns c, decks d
		WHERE c.table_schema = current_schema() AND c.table_name = 'decks' AND c.column_name = 'search_marks' AND d.id = $1
	`, deckID).Scan(&marksType, &indexed, &title, &unmarked); err != nil {
		t.Fatalf("inspect decks: %v", err)
	}
	if marksType != "_int8" || !indexed || title != "Older deck" || !unmarked {
		t.Fatalf("after 000157: type=%q indexed=%v title=%q unmarked=%v", marksType, indexed, title, unmarked)
	}
}
