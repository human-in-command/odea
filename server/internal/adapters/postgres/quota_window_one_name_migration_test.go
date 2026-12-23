package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestQuotaWindowOneNameMigration000088(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000088_")); err != nil {
		t.Fatalf("migrate pre-000088: %v", err)
	}
	var owner, account int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, state) VALUES ('qw', 'Qw', 'qw@example.test', 'active') RETURNING id
	`).Scan(&owner); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key)
		VALUES ($1, 'anthropic', 'Claude', 'subscription', 'anthropic:qw') RETURNING id
	`, owner).Scan(&account); err != nil {
		t.Fatalf("seed tool account: %v", err)
	}
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	// In scope "" the English name is the newer one, in scope "old-english" the
	// former one is.
	for _, row := range []struct {
		scope, window string
		used          float64
		age           time.Duration
	}{
		{"", "semaine", 10, 2 * time.Hour}, {"", "week", 20, time.Hour},
		{"old-english", "week", 30, 2 * time.Hour}, {"old-english", " Semaine ", 40, time.Hour},
		{"", "Jour", 50, time.Hour}, {"", "mois", 60, time.Hour},
		{"", "5h", 70, time.Hour}, {"", "custom", 80, time.Hour},
	} {
		for _, table := range []string{"quotas", "quota_history"} {
			columns, values := "tool_account_id, scope, window_name, utilization, measured_at", "$1, $2, $3, $4, $5"
			args := []any{account, row.scope, row.window, row.used, base.Add(-row.age)}
			if table == "quotas" {
				columns, values = columns+", source, reliability", values+", 'connector', 'official'"
			} else {
				columns, values = columns+", owner_user_id", values+", $6"
				args = append(args, owner)
			}
			if _, err := pool.Exec(ctx, `INSERT INTO `+table+` (`+columns+`) VALUES (`+values+`)`, args...); err != nil {
				t.Fatalf("seed %s %q: %v", table, row.window, err)
			}
		}
	}

	read := func(query string) string {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, query).Scan(&got); err != nil {
			t.Fatalf("read: %v", err)
		}
		return got
	}
	const current = `SELECT string_agg(scope || ':' || window_name || '=' || utilization, ',' ORDER BY scope, window_name) FROM quotas`
	const history = `SELECT string_agg(window_name || '=' || utilization, ',' ORDER BY utilization) FROM quota_history`
	check := func() {
		t.Helper()
		if got, want := read(current), ":5h=70,:custom=80,:day=50,:month=60,:week=20,old-english:week=40"; got != want {
			t.Fatalf("quotas = %s, want %s", got, want)
		}
		if got, want := read(history), "week=10,week=20,week=30,week=40,day=50,month=60,5h=70,custom=80"; got != want {
			t.Fatalf("quota_history = %s, want %s", got, want)
		}
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000088: %v", err)
	}
	check()
	// A second run of the very same file changes nothing.
	body, err := fs.ReadFile(migrations.FS, "000088_quota_window_one_name.sql")
	if err != nil {
		t.Fatalf("read 000088: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000088: %v", err)
	}
	check()
}
