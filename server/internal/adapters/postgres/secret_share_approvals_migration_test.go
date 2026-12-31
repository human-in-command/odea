package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestSecretShareApprovalsMigration000146(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000146_")); err != nil {
		t.Fatalf("migrate pre-000146: %v", err)
	}
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	seed := seedTermination(t, ctx, pool, now)
	threadID := pgSeedOne(t, ctx, pool, `
		INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Secrets', $1, $2, 'personal') RETURNING id
	`, seed.userID, seed.agentID)
	messageID := pgSeedOne(t, ctx, pool, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		VALUES ($1, $2, 'message', $3, '[Secret entrusted]', $4) RETURNING id
	`, threadID, seed.userID, seed.agentID, now)
	const insertSecret = `
		INSERT INTO secrets (message_id, thread_id, entrusted_by, entrusted_at, expires_at, recipient_count)
		VALUES ($1, $2, $3, $4, $5, 1) RETURNING id
	`
	oldID := pgSeedOne(t, ctx, pool, insertSecret, messageID, threadID, seed.agentID, now, now.Add(time.Hour))

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000146: %v", err)
	}
	if kept := pgSeedOne(t, ctx, pool, `SELECT message_id FROM secrets WHERE id = $1`, oldID); kept != messageID {
		t.Fatalf("message of the old secret = %d, want %d", kept, messageID)
	}
	heldID := pgSeedOne(t, ctx, pool, insertSecret, nil, threadID, seed.agentID, now, now.Add(time.Hour))
	pgExec(t, ctx, pool, `
		INSERT INTO secret_share_approvals (secret_id, owner_user_id, sender_session_id, recipient_session_id) VALUES ($1, $2, $3, $4)
	`, heldID, seed.userID, seed.firstID, seed.targetID)
	body, err := fs.ReadFile(migrations.FS, "000146_secret_share_approvals.sql")
	if err != nil {
		t.Fatalf("read 000146: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000146: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE secret_share_approvals SET state = 'approved', closed_at = $2 WHERE secret_id = $1`, heldID, now); err == nil {
		t.Fatal("an approval without the person who gave it must be refused")
	}
}
