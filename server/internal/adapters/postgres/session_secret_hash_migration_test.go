package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestSessionSecretHashMigration000083 upgrades a populated database from
// pre-000083, re-runs 000083 for idempotency, and checks that existing session
// rows keep NULL, that the column accepts NULL and 64-character hashes, and
// that the CHECK rejects any other length, including the empty string.
func TestSessionSecretHashMigration000083(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000083_")); err != nil {
		t.Fatalf("migrate pre-000083: %v", err)
	}

	var userID, machineID, agentID, sessionID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('owner83', 'Owner', 'owner83@example.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box83', 'machine') RETURNING id`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'gemini', 'worker', 'demo') RETURNING id`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'op083', 'gemini', 'poll', now(), now()) RETURNING id
	`, agentID).Scan(&sessionID); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000083: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000083_session_secret_hash.sql")
	if err != nil {
		t.Fatalf("read 000083: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000083: %v", err)
	}

	var existing *string
	if err := pool.QueryRow(ctx, `SELECT secret_hash FROM sessions WHERE id = $1`, sessionID).Scan(&existing); err != nil || existing != nil {
		t.Fatalf("existing session secret_hash = %v, err=%v, want NULL", existing, err)
	}

	hash64 := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if _, err := pool.Exec(ctx, `UPDATE sessions SET secret_hash = $2 WHERE id = $1`, sessionID, hash64); err != nil {
		t.Fatalf("CHECK must accept a 64-character hash: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET secret_hash = NULL WHERE id = $1`, sessionID); err != nil {
		t.Fatalf("CHECK must accept NULL: %v", err)
	}
	for _, bad := range []string{"", hash64[:63], hash64 + "0"} {
		if _, err := pool.Exec(ctx, `UPDATE sessions SET secret_hash = $2 WHERE id = $1`, sessionID, bad); err == nil {
			t.Fatalf("CHECK must reject a secret_hash of length %d", len(bad))
		}
	}
}
