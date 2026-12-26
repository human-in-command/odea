package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestRemoveToolEndSubscriptionMigration000101(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000101_")); err != nil {
		t.Fatalf("migrate pre-000101: %v", err)
	}
	var userID, machineID, accountID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('mig101-owner', 'Mig 101 Owner', 'mig101-owner@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind)
		VALUES ($1, 'mig101-machine', 'machine')
		RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key)
		VALUES ($1, 'anthropic', 'Claude Max', 'subscription', 'anthropic:mig101')
		RETURNING id
	`, userID).Scan(&accountID); err != nil {
		t.Fatalf("seed tool account: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000101: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
		VALUES ($1, 'tool', 'codex', 'removed', now(), 'mig101-owner')
	`, machineID); err != nil {
		t.Fatalf("insert tool removed choice: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
		VALUES ($1, 'tool', 'claude', 'detected', now(), 'mig101-owner')
	`, machineID); err != nil {
		t.Fatalf("insert tool detected choice: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
		VALUES ($1, 'root', '/tmp/mig101', 'removed', now(), 'mig101-owner')
	`, machineID); err == nil {
		t.Fatal("expected inventory_choices check to reject state='removed' on kind='root'")
	}

	var endedAt *time.Time
	var endedBy *string
	if err := pool.QueryRow(ctx, `
		SELECT ended_at, ended_by FROM tool_accounts WHERE id = $1
	`, accountID).Scan(&endedAt, &endedBy); err != nil {
		t.Fatalf("read migrated tool account: %v", err)
	}
	if endedAt != nil || endedBy != nil {
		t.Fatalf("expected nil ended_at/ended_by after migration, got (%v, %v)", endedAt, endedBy)
	}

	if _, err := pool.Exec(ctx, `
		UPDATE tool_accounts SET ended_at = now() WHERE id = $1
	`, accountID); err == nil {
		t.Fatal("expected tool_accounts_ended_pair_check to reject ended_at without ended_by")
	}
	if _, err := pool.Exec(ctx, `
		UPDATE tool_accounts SET ended_at = now(), ended_by = 'mig101-owner' WHERE id = $1
	`, accountID); err != nil {
		t.Fatalf("end tool account: %v", err)
	}

	body, err := fs.ReadFile(migrations.FS, "000101_remove_tool_end_subscription.sql")
	if err != nil {
		t.Fatalf("read 000101: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000101: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT ended_at, ended_by FROM tool_accounts WHERE id = $1
	`, accountID).Scan(&endedAt, &endedBy); err != nil {
		t.Fatalf("read tool account after re-run: %v", err)
	}
	if endedAt == nil || endedBy == nil || *endedBy != "mig101-owner" {
		t.Fatalf("ended fields lost after re-run: (%v, %v)", endedAt, endedBy)
	}
}
