package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/ports"
)

// TestPresenceExpiryIndexMigration000078 drops the expiry index of a populated
// presence table, then checks that the rows stay and that the purge removes the
// expired one and keeps the live one.
func TestPresenceExpiryIndexMigration000078(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000078_")); err != nil {
		t.Fatalf("migrate pre-000078: %v", err)
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	const expired, live = int64(1), int64(2)
	if _, err := pool.Exec(ctx, `
		INSERT INTO ephemeral_session_presence (session_id, last_seen_at, expires_at)
		VALUES ($1, $3, $4), ($2, $3, $5)
	`, expired, live, now, now.Add(-time.Minute), now.Add(time.Minute)); err != nil {
		t.Fatalf("seed presence: %v", err)
	}

	indexExists := func() bool {
		t.Helper()
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass('ix_ephemeral_session_presence_expires') IS NOT NULL`).Scan(&exists); err != nil {
			t.Fatalf("look up index: %v", err)
		}
		return exists
	}
	if !indexExists() {
		t.Fatal("the expiry index must exist before 000078")
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000078: %v", err)
	}
	if indexExists() {
		t.Fatal("000078 must drop the expiry index")
	}

	remaining := func() []int64 {
		t.Helper()
		var ids []int64
		if err := pool.QueryRow(ctx, `SELECT array_agg(session_id ORDER BY session_id) FROM ephemeral_session_presence`).Scan(&ids); err != nil {
			t.Fatalf("read presence: %v", err)
		}
		return ids
	}
	if got := remaining(); len(got) != 2 {
		t.Fatalf("rows after upgrade = %v, want the seeded pair", got)
	}

	// Idempotent rerun: forget the applied version so the migrator runs it again.
	if _, err := pool.Exec(ctx, `DELETE FROM schema_migrations WHERE version = '000078_drop_presence_expiry_index.sql'`); err != nil {
		t.Fatalf("forget migration 000078: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("rerun 000078: %v", err)
	}

	if _, err := postgres.NewEphemeralStore(pool, ports.NewFakeClock(now)).SweepExpired(ctx); err != nil {
		t.Fatalf("SweepExpired: %v", err)
	}
	if got := remaining(); len(got) != 1 || got[0] != live {
		t.Fatalf("rows after the purge = %v, want only the live one (%d)", got, live)
	}
}
