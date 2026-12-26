package postgres_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestSearchMarksMigration000100(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000100_")); err != nil {
		t.Fatalf("migrate pre-000100: %v", err)
	}

	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	var userID, machineID, agentID, threadID, messageID, deckID, docID, blockID, decisionID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('marks_mig', 'Marks Mig', 'marks-mig@example.test', TRUE, $1) RETURNING id
	`, now).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'migbox', 'machine', $2) RETURNING id
	`, userID, now).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'mig-worker', 'claude-code', 'perso/odea') RETURNING id
	`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id)
		VALUES ('Pre-migration thread', $1, 'personal', $2) RETURNING id
	`, agentID, userID).Scan(&threadID); err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content)
		VALUES ($1, $2, 'message', $3, 'pre-migration zebra message') RETURNING id
	`, threadID, userID, agentID).Scan(&messageID); err != nil {
		t.Fatalf("seed message: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO decks (thread_id, title, owner_agent, state)
		VALUES ($1, 'Pre-migration deck', $2, 'ready') RETURNING id
	`, threadID, agentID).Scan(&deckID); err != nil {
		t.Fatalf("seed deck: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO documents (thread_id, deck_id, title, content, created_by)
		VALUES ($1, $2, 'Legacy doc', 'legacy body', $3) RETURNING id
	`, threadID, deckID, agentID).Scan(&docID); err != nil {
		t.Fatalf("seed document: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO blocks (deck_id, thread_id, position, type, content, version, created_by, owner_agent, updated_by)
		VALUES ($1, $2, 1, 'text', 'pre-migration block', 1, $3, $3, $3) RETURNING id
	`, deckID, threadID, agentID).Scan(&blockID); err != nil {
		t.Fatalf("seed block: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO decisions (thread_id, kind, text, author_agent)
		VALUES ($1, 'decision', 'pre-migration decision', $2) RETURNING id
	`, threadID, agentID).Scan(&decisionID); err != nil {
		t.Fatalf("seed decision: %v", err)
	}

	var preDocVector bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = 'documents' AND column_name = 'search_vector'
		)`).Scan(&preDocVector); err != nil || !preDocVector {
		t.Fatalf("expected documents.search_vector before 000100: exists=%v err=%v", preDocVector, err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000100: %v", err)
	}

	for _, table := range []string{"threads", "messages", "blocks", "decisions"} {
		var keyType, marksType string
		if err := pool.QueryRow(ctx, `
			SELECT data_type FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND column_name = 'content_key_id'
		`, table).Scan(&keyType); err != nil || keyType != "text" {
			t.Fatalf("%s.content_key_id type = %q, err = %v", table, keyType, err)
		}
		if err := pool.QueryRow(ctx, `
			SELECT udt_name FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND column_name = 'search_marks'
		`, table).Scan(&marksType); err != nil || marksType != "_int8" {
			t.Fatalf("%s.search_marks udt = %q, err = %v", table, marksType, err)
		}
		var idxExists bool
		idxName := "ix_" + table + "_search_marks"
		if err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_indexes
				WHERE schemaname = current_schema() AND tablename = $1 AND indexname = $2
			)`, table, idxName).Scan(&idxExists); err != nil || !idxExists {
			t.Fatalf("expected index %s on %s: exists=%v err=%v", idxName, table, idxExists, err)
		}
	}

	var docVectorAfter, docIndexAfter bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = 'documents' AND column_name = 'search_vector'
		)`).Scan(&docVectorAfter); err != nil || docVectorAfter {
		t.Fatalf("documents.search_vector must be dropped: exists=%v err=%v", docVectorAfter, err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = current_schema() AND indexname = 'ix_documents_search_vector'
		)`).Scan(&docIndexAfter); err != nil || docIndexAfter {
		t.Fatalf("ix_documents_search_vector must be dropped: exists=%v err=%v", docIndexAfter, err)
	}

	for _, table := range []string{"threads", "messages", "blocks", "repository_sheet_versions"} {
		var kept bool
		if err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = current_schema() AND table_name = $1 AND column_name = 'search_vector'
			)`, table).Scan(&kept); err != nil || !kept {
			t.Fatalf("%s.search_vector must be kept: exists=%v err=%v", table, kept, err)
		}
	}

	for table, id := range map[string]int64{
		"threads":   threadID,
		"messages":  messageID,
		"blocks":    blockID,
		"decisions": decisionID,
	} {
		var keyID *string
		var marks []int64
		if err := pool.QueryRow(ctx, `SELECT content_key_id, search_marks FROM `+table+` WHERE id = $1`, id).Scan(&keyID, &marks); err != nil {
			t.Fatalf("read pre-migration %s %d: %v", table, id, err)
		}
		if keyID != nil || marks != nil {
			t.Fatalf("pre-migration %s %d must stay plain: keyID=%v marks=%v", table, id, keyID, marks)
		}
	}

	body, err := fs.ReadFile(migrations.FS, "000100_search_marks.sql")
	if err != nil {
		t.Fatalf("read 000100: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000100 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000100 idempotency: %v", err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM schema_migrations WHERE version = '000100_search_marks.sql'`); err != nil {
		t.Fatalf("forget 000100: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("re-apply 000100 via MigrateFromFS: %v", err)
	}

	_ = docID
	if err := domain.ValidateStoredTextInventory(domain.StoredTextInventory()); err != nil {
		t.Fatalf("inventory invalid: %v", err)
	}
}
