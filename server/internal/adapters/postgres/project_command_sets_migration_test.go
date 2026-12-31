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

func TestProjectCommandSetsMigration000149(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000149_")); err != nil {
		t.Fatalf("migrate pre-000149: %v", err)
	}
	var userID, machineID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'workstation', 'machine') RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000149: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000149_project_command_sets.sql")
	if err != nil {
		t.Fatalf("read 000149: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000149: %v", err)
	}
	insert := func(folder string, lapsed bool, approvedAt any) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO project_command_sets (machine_id, owner_user_id, project, folder, fingerprint, commands,
				lapsed, approved_at, seen_at)
			VALUES ($1, $2, '/repo', $3, $4, '[]', $5, $6, now())
		`, machineID, userID, folder, strings.Repeat("a", 64), lapsed, approvedAt)
		return err
	}
	if err := insert("/repo", false, nil); err != nil {
		t.Fatalf("first set: %v", err)
	}
	if err := insert("/repo", false, nil); err == nil {
		t.Fatal("second set for one folder accepted")
	}
	if err := insert("/other", true, time.Now()); err == nil {
		t.Fatal("approved and lapsed accepted")
	}
}
