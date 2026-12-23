package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestFactorAlertCodeChangedMigration000089 upgrades a populated database so a
// code change can be alerted: stored alerts are kept, "changed" is accepted,
// any other action stays refused, and a second run is harmless.
func TestFactorAlertCodeChangedMigration000089(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000089_")); err != nil {
		t.Fatalf("migrate pre-000089: %v", err)
	}
	var userID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('alert-owner', 'Alert Owner', 'alert-owner@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	insert := func(action, kind string) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO ui_factor_alerts (user_id, action, kind, ip, origin)
			VALUES ($1, $2, $3, '192.0.2.10', 'lan')
		`, userID, action, kind)
		return err
	}
	for _, action := range []string{"added", "removed"} {
		if err := insert(action, "passkey"); err != nil {
			t.Fatalf("seed %s alert: %v", action, err)
		}
	}
	if err := insert("changed", "code"); err == nil {
		t.Fatal("changed accepted before 000089")
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000089: %v", err)
	}
	if err := insert("changed", "code"); err != nil {
		t.Fatalf("changed alert after migration: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000089_factor_alert_code_changed.sql")
	if err != nil {
		t.Fatalf("read 000089: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000089: %v", err)
	}
	if err := insert("renamed", "code"); err == nil {
		t.Fatal("unknown action accepted")
	}
	var stored int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ui_factor_alerts WHERE user_id = $1`, userID).Scan(&stored); err != nil || stored != 3 {
		t.Fatalf("stored alerts = (%d, %v), want 3", stored, err)
	}
}
