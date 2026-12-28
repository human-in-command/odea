package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestPresenceActivityBackgroundMigration000109(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000109_")); err != nil {
		t.Fatalf("migrate pre-000109: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO ephemeral_session_presence (session_id, last_seen_at, activity_state, activity_detail, expires_at)
		VALUES (1, now(), 'idle', 'job de fond', now() + interval '1 hour')
	`); err != nil {
		t.Fatalf("seed presence: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000109: %v", err)
	}

	read := func() bool {
		var background bool
		if err := pool.QueryRow(ctx,
			`SELECT activity_background FROM ephemeral_session_presence WHERE session_id = 1`,
		).Scan(&background); err != nil {
			t.Fatalf("read activity_background: %v", err)
		}
		return background
	}
	if read() {
		t.Fatal("activity_background on an older row = true, want false")
	}
	if _, err := pool.Exec(ctx, `UPDATE ephemeral_session_presence SET activity_background = TRUE`); err != nil {
		t.Fatalf("set activity_background: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000109_presence_activity_background.sql")
	if err != nil {
		t.Fatalf("read 000109: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000109: %v", err)
	}
	if !read() {
		t.Fatal("activity_background after re-run = false, want true")
	}
}
