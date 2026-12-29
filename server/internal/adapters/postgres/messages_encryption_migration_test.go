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

func TestMessagesEncryptionMigration000119(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000119_")); err != nil {
		t.Fatalf("migrate pre-000119: %v", err)
	}

	now := time.Date(2026, 12, 29, 2, 0, 0, 0, time.UTC)
	userID := pgSeedOne(t, ctx, pool, `INSERT INTO users (login, display_name, email, state) VALUES ('msgenc_mig', 'MsgEnc Mig', 'msgenc-mig@example.test', 'active') RETURNING id`)
	machID := pgSeedOne(t, ctx, pool, `INSERT INTO machines (owner_user_id, name, kind, created_at) VALUES ($1, 'msgenc-box', 'machine', $2) RETURNING id`, userID, now)
	agentID := pgSeedOne(t, ctx, pool, `INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'msgenc_mig', 'aucun', $2) RETURNING id`, machID, userID)
	threadID := pgSeedOne(t, ctx, pool, `INSERT INTO threads (subject, owner_user_id, created_by, scope, created_at, last_activity_at) VALUES ('Legacy thread', $1, $2, 'personal', $3, $3) RETURNING id`, userID, agentID, now)
	plainMsgID := pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, summary, created_at)
		VALUES ($1, $2, 'message', $3, 'legacy plain message', 'legacy summary', $4)
		RETURNING id
	`, threadID, userID, agentID, now)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000119: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000119_messages_encryption.sql")
	if err != nil {
		t.Fatalf("read 000119: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000119 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000119 idempotency: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM schema_migrations WHERE version = '000119_messages_encryption.sql'`); err != nil {
		t.Fatalf("forget 000119: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("re-apply 000119 via MigrateFromFS: %v", err)
	}

	var gotContent string
	var gotKeyID *string
	if err := pool.QueryRow(ctx, `SELECT content, content_key_id FROM messages WHERE id = $1`, plainMsgID).Scan(&gotContent, &gotKeyID); err != nil {
		t.Fatalf("read legacy plain message: %v", err)
	}
	if gotContent != "legacy plain message" || gotKeyID != nil {
		t.Fatalf("legacy message = (%q, %v), want plain", gotContent, gotKeyID)
	}

	ring, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("c3", 32))
	if err != nil {
		t.Fatalf("ring: %v", err)
	}
	longSummary := strings.Repeat("s", 200)
	sealedContent, keyID, err := domain.WriteStoredContent(domain.ContentEncryptionOn, ring, domain.ThreadContentScope("messages", "content", threadID), "encrypted body")
	if err != nil {
		t.Fatalf("seal content: %v", err)
	}
	sealedSummary, _, err := domain.WriteStoredContent(domain.ContentEncryptionOn, ring, domain.ThreadContentScope("messages", "summary", threadID), longSummary)
	if err != nil {
		t.Fatalf("seal summary: %v", err)
	}
	if len(sealedSummary) <= 200 {
		t.Fatalf("expected sealed summary > 200 chars, got %d", len(sealedSummary))
	}
	encMsgID := pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, summary, content_key_id, created_at)
		VALUES ($1, $2, 'message', $3, $4, $5, $6, $7)
		RETURNING id
	`, threadID, userID, agentID, sealedContent, sealedSummary, keyID, now)
	if encMsgID <= 0 {
		t.Fatalf("expected positive encrypted message id, got %d", encMsgID)
	}

	for name, badKeyID := range map[string]string{
		"empty":    "",
		"blank":    "   ",
		"too long": strings.Repeat("k", 65),
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, content_key_id, created_at)
			VALUES ($1, $2, 'message', $3, 'body', $4, $5)
		`, threadID, userID, agentID, badKeyID, now); err == nil {
			t.Errorf("expected messages_content_key_id_check to reject %s key_id %q", name, badKeyID)
		}
	}
}
