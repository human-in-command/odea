package postgres_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

func TestRetireProjectCommandSetsMigration000186(t *testing.T) {
	pool := testpg.NewDatabaseBeforeMigration(t, "000186_")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	var userID, machineID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@example.test') RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'workstation', 'machine') RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}

	now := time.Now().UTC()
	for _, row := range []struct {
		folder     string
		approvedAt any
	}{
		{folder: "/repo", approvedAt: now},
		{folder: "/repo-pending", approvedAt: nil},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO project_command_sets (machine_id, owner_user_id, project, folder, fingerprint, commands,
				lapsed, approved_at, seen_at)
			VALUES ($1, $2, '/repo', $3, $4, '[]', FALSE, $5, $6)
		`, machineID, userID, row.folder, strings.Repeat("a", 64), row.approvedAt, now); err != nil {
			t.Fatalf("seed project_command_sets %s: %v", row.folder, err)
		}
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrationsThrough(t, "000186_")); err != nil {
		t.Fatalf("migrate 000186: %v", err)
	}

	var tableName *string
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.project_command_sets')::text`).Scan(&tableName); err != nil {
		t.Fatalf("check table dropped: %v", err)
	}
	if tableName != nil {
		t.Fatalf("project_command_sets still present after 000186: %q", *tableName)
	}

	body, err := fs.ReadFile(migrations.FS, "000186_retire_project_command_sets.sql")
	if err != nil {
		t.Fatalf("read 000186: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000186: %v", err)
	}

	var keptMachines int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM machines WHERE id = $1`, machineID).Scan(&keptMachines); err != nil {
		t.Fatalf("check machine kept: %v", err)
	}
	if keptMachines != 1 {
		t.Fatalf("machine count = %d, want 1", keptMachines)
	}
}
