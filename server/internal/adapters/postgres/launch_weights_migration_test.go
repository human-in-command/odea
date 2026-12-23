package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestLaunchWeightsMigration000040 upgrades a database in use: no weight is set, a row
// written holds, and the migration can run twice. The table is kept though no longer read.
func TestLaunchWeightsMigration000040(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000040_")); err != nil {
		t.Fatalf("migrate pre-000040: %v", err)
	}
	var userID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email) VALUES ('weight-owner', 'Owner', 'weight-owner@example.test') RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key) VALUES
		($1, 'google', 'Google', 'subscription', 'google:1'),
		($1, 'google', 'Google', 'subscription', 'google:2'),
		($1, 'anthropic', 'Claude', 'subscription', 'anthropic:1')
	`, userID); err != nil {
		t.Fatalf("seed tool accounts: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000040: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000040_launch_weights.sql")
	if err != nil {
		t.Fatalf("read 000040: %v", err)
	}

	check := func(want map[string]string) {
		t.Helper()
		for provider, w := range want {
			var got string
			if err := pool.QueryRow(ctx, `
				SELECT COALESCE((SELECT weight FROM launch_weights WHERE owner_user_id = $1 AND provider = $2), 'normal')
			`, userID, provider).Scan(&got); err != nil {
				t.Fatalf("read the weight of %s: %v", provider, err)
			}
			if got != w {
				t.Fatalf("weight of %s = %q, want %q", provider, got, w)
			}
		}
	}
	check(map[string]string{"google": "normal", "anthropic": "normal"})
	if _, err := pool.Exec(ctx, `INSERT INTO launch_weights (owner_user_id, provider, weight) VALUES ($1, 'google', 'more')`, userID); err != nil {
		t.Fatalf("set a weight: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000040: %v", err)
	}
	check(map[string]string{"google": "more", "anthropic": "normal"})
}
