package postgres_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestMachineLoadMigration000082 upgrades a populated database, re-runs the
// migration, and checks that the figures stay NULL when unread and that the
// constraints refuse out-of-range values.
func TestMachineLoadMigration000082(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000082_")); err != nil {
		t.Fatalf("migrate pre-000082: %v", err)
	}
	var userID, machineID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email) VALUES ('owner78', 'Owner', 'owner78@example.test') RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box78', 'machine') RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000082: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000082_machine_load.sql")
	if err != nil {
		t.Fatalf("read 000082: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000082: %v", err)
	}
	for _, line := range strings.Split(string(body), "\n") {
		if !strings.HasPrefix(line, "--") && strings.Contains(strings.ToUpper(line), "CONCURRENTLY") {
			t.Fatalf("000082 must stay single-transaction safe: %s", line)
		}
	}

	minute := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	// A minute with nothing read: every figure stays NULL, never 0.
	if _, err := pool.Exec(ctx, `INSERT INTO machine_load (machine_id, minute) VALUES ($1, $2)`, machineID, minute); err != nil {
		t.Fatalf("insert empty minute: %v", err)
	}
	var nulls int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM machine_load
		WHERE machine_id = $1 AND cpu_percent IS NULL AND cpu_percent_max IS NULL AND cpu_count IS NULL
		  AND memory_used_bytes IS NULL AND memory_total_bytes IS NULL AND gpus IS NULL
	`, machineID).Scan(&nulls); err != nil || nulls != 1 {
		t.Fatalf("empty minute should keep NULL figures: nulls=%d err=%v", nulls, err)
	}
	// The same machine and minute twice is refused by the key; the repository uses ON CONFLICT.
	if _, err := pool.Exec(ctx, `INSERT INTO machine_load (machine_id, minute) VALUES ($1, $2)`, machineID, minute); err == nil {
		t.Fatalf("duplicate (machine, minute) must be refused")
	}
	// The sweeper keeps 30 days: an older minute goes, a recent one stays.
	old := minute.AddDate(0, 0, -40)
	if _, err := pool.Exec(ctx, `INSERT INTO machine_load (machine_id, minute) VALUES ($1, $2)`, machineID, old); err != nil {
		t.Fatalf("insert old minute: %v", err)
	}
	purged, err := postgres.NewWorkerRepo(pool).PurgeOldRecords(ctx, minute.AddDate(0, 0, -7), minute.AddDate(0, 0, -90), minute.AddDate(0, 0, -30), 1000)
	if err != nil || purged.MachineLoad != 1 {
		t.Fatalf("purge machine load: %+v err=%v, want 1 minute purged", purged, err)
	}
	// Out-of-range figures are refused by the schema as well.
	for _, bad := range []string{
		`UPDATE machine_load SET cpu_percent = 101 WHERE machine_id = $1`,
		`UPDATE machine_load SET cpu_count = 0 WHERE machine_id = $1`,
		`UPDATE machine_load SET memory_used_bytes = 10, memory_total_bytes = 5 WHERE machine_id = $1`,
		`UPDATE machine_load SET gpus = '{}'::jsonb WHERE machine_id = $1`,
	} {
		if _, err := pool.Exec(ctx, bad, machineID); err == nil {
			t.Fatalf("constraint should refuse: %s", bad)
		}
	}
}
