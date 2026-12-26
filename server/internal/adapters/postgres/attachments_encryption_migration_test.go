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
)

func TestAttachmentEncryptionMigration000099(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000099_")); err != nil {
		t.Fatalf("migrate pre-000099: %v", err)
	}

	var userID, machineID, agentID, threadID, plainAttID int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('attowner', 'Att Owner', 'attowner@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'attbox', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'attowner', 'aucun', $2) RETURNING id`, machineID, userID)
	seed(&threadID, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Attachments', $1, $2, 'personal') RETURNING id`, userID, agentID)
	seed(&plainAttID, `
		INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, created_by)
		VALUES ($1, 'legacy-plain.txt', 'text/plain', 42, repeat('a', 64), 'threads/1/legacy.txt', $2)
		RETURNING id
	`, threadID, agentID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000099: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000099_attachment_encryption.sql")
	if err != nil {
		t.Fatalf("read 000099: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000099: %v", err)
	}

	var (
		gotName  string
		gotKeyID *string
	)
	if err := pool.QueryRow(ctx, `SELECT name, content_key_id FROM attachments WHERE id = $1`, plainAttID).Scan(&gotName, &gotKeyID); err != nil {
		t.Fatalf("read legacy attachment: %v", err)
	}
	if gotName != "legacy-plain.txt" || gotKeyID != nil {
		t.Fatalf("legacy attachment = (%q, %v), want ('legacy-plain.txt', nil)", gotName, gotKeyID)
	}

	ring, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("b2", 32))
	if err != nil {
		t.Fatalf("ring: %v", err)
	}
	longPlainName := strings.Repeat("a", 120)
	sealedName, keyID, err := domain.EncryptAttachmentName(domain.ContentEncryptionOn, ring, threadID, longPlainName)
	if err != nil {
		t.Fatalf("EncryptAttachmentName: %v", err)
	}
	if len(sealedName) <= 120 {
		t.Fatalf("expected sealed name > 120 chars to exercise widened constraint, got %d", len(sealedName))
	}
	var encAttID int64
	seed(&encAttID, `
		INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, content_key_id, created_by)
		VALUES ($1, $2, 'application/pdf', 1024, repeat('b', 64), 'threads/1/enc.pdf', $3, $4)
		RETURNING id
	`, threadID, sealedName, keyID, agentID)

	var storedName string
	var storedKeyID *string
	if err := pool.QueryRow(ctx, `SELECT name, content_key_id FROM attachments WHERE id = $1`, encAttID).Scan(&storedName, &storedKeyID); err != nil {
		t.Fatalf("read encrypted attachment: %v", err)
	}
	opened, err := domain.DecryptAttachmentName(ring, threadID, storedKeyID, storedName)
	if err != nil || opened != longPlainName {
		t.Fatalf("DecryptAttachmentName = (%q, %v), want %q", opened, err, longPlainName)
	}

	// Plain row with >120 chars must still be rejected.
	if _, err := pool.Exec(ctx, `
		INSERT INTO attachments (thread_id, name, content_type, size_bytes, sha256, object_key, created_by)
		VALUES ($1, $2, 'text/plain', 10, repeat('c', 64), 'threads/1/too-long.txt', $3)
	`, threadID, strings.Repeat("x", 121), agentID); err == nil {
		t.Fatal("expected plain attachment >120 chars to fail CHECK constraint")
	}
}
