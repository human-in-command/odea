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

var otherContentEncryptionTables000121 = []string{
	"actions",
	"agent_feedback",
	"breadcrumbs",
	"decisions",
	"entry_requests",
	"gateway_proposals",
	"handoffs",
	"mandate_transfers",
	"pending_agent_invites",
	"permission_requests",
	"presets",
	"request_statuses",
	"secrets",
	"served_welcomes",
	"sessions",
	"thread_pins",
	"thread_steps",
	"threads",
	"wakeups",
}

func TestOtherContentEncryptionMigration000121(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000121_")); err != nil {
		t.Fatalf("migrate pre-000121: %v", err)
	}

	now := time.Date(2026, 12, 29, 1, 0, 0, 0, time.UTC)
	userID := pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('mig121', 'Mig 121', 'mig121@example.test', TRUE, $1) RETURNING id
	`, now)
	machID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'mig121box', 'machine', $2) RETURNING id
	`, userID, now)
	agentID := pgSeedOne(t, ctx, pool, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'mig121-agent', 'codex', 'perso/odea') RETURNING id
	`, machID)
	threadID := pgSeedOne(t, ctx, pool, `
		INSERT INTO threads (subject, created_by, scope, owner_user_id)
		VALUES ('Legacy pre-000121 thread', $1, 'personal', $2) RETURNING id
	`, agentID, userID)
	decisionID := pgSeedOne(t, ctx, pool, `
		INSERT INTO decisions (thread_id, kind, text, author_agent)
		VALUES ($1, 'decision', 'Legacy decision', $2) RETURNING id
	`, threadID, agentID)
	presetID := pgSeedOne(t, ctx, pool, `
		INSERT INTO presets (owner_user_id, title, content, place)
		VALUES ($1, 'Legacy preset', 'Legacy body', 'thread') RETURNING id
	`, userID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000121: %v", err)
	}

	for _, table := range otherContentEncryptionTables000121 {
		var colType string
		if err := pool.QueryRow(ctx, `
			SELECT data_type
			FROM information_schema.columns
			WHERE table_schema = current_schema()
			  AND table_name = $1
			  AND column_name = 'content_key_id'
		`, table).Scan(&colType); err != nil || colType != "text" {
			t.Fatalf("%s.content_key_id type = %q, err = %v", table, colType, err)
		}
		var hasCheck bool
		constraint := table + "_content_key_id_check"
		if err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM pg_constraint c
				JOIN pg_class r ON r.oid = c.conrelid
				JOIN pg_namespace n ON n.oid = r.relnamespace
				WHERE n.nspname = current_schema()
				  AND r.relname = $1
				  AND c.conname = $2
				  AND c.contype = 'c'
			)
		`, table, constraint).Scan(&hasCheck); err != nil || !hasCheck {
			t.Fatalf("expected CHECK constraint %s on %s: exists=%v err=%v", constraint, table, hasCheck, err)
		}
	}

	for table, id := range map[string]int64{
		"threads":   threadID,
		"decisions": decisionID,
		"presets":   presetID,
	} {
		var keyID *string
		if err := pool.QueryRow(ctx, `SELECT content_key_id FROM `+table+` WHERE id = $1`, id).Scan(&keyID); err != nil {
			t.Fatalf("read legacy %s %d: %v", table, id, err)
		}
		if keyID != nil {
			t.Fatalf("legacy %s %d content_key_id = %q, want nil", table, id, *keyID)
		}
	}

	for _, bad := range []string{"", "   ", strings.Repeat("k", 65)} {
		if _, err := pool.Exec(ctx, `UPDATE threads SET content_key_id = $1 WHERE id = $2`, bad, threadID); err == nil {
			t.Fatalf("expected CHECK failure for threads.content_key_id=%q", bad)
		}
		if _, err := pool.Exec(ctx, `UPDATE presets SET content_key_id = $1 WHERE id = $2`, bad, presetID); err == nil {
			t.Fatalf("expected CHECK failure for presets.content_key_id=%q", bad)
		}
	}

	body, err := fs.ReadFile(migrations.FS, "000121_other_content_encryption.sql")
	if err != nil {
		t.Fatalf("read 000121: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000121 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000121 idempotency: %v", err)
	}

	if err := domain.ValidateStoredTextInventory(domain.StoredTextInventory()); err != nil {
		t.Fatalf("inventory invalid: %v", err)
	}
}
