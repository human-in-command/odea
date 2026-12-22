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

func TestGlobalMCPInventoryChoiceMigration000074(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000074_")); err != nil {
		t.Fatalf("migrate pre-000074: %v", err)
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var userID, machineID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('mcpuser', 'MCP User', 'mcp@example.test', TRUE, $1) RETURNING id
	`, now).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface, created_at)
		VALUES ($1, 'devbox', 'machine', FALSE, FALSE, $2) RETURNING id
	`, userID, now).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	for _, s := range []struct{ kind, key, state string }{
		{"tool", "claude-code", "confirmed"},
		{"root", "/srv/work", "confirmed"},
		{"repository", "/srv/work/app", "confirmed"},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
			VALUES ($1, $2, $3, $4, $5, 'seed')
		`, machineID, s.kind, s.key, s.state, now); err != nil {
			t.Fatalf("seed choice %s/%s: %v", s.kind, s.key, err)
		}
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000074: %v", err)
	}

	// Existing rows remain intact.
	var existingCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM inventory_choices WHERE machine_id = $1
	`, machineID).Scan(&existingCount); err != nil {
		t.Fatalf("count existing rows: %v", err)
	}
	if existingCount != 3 {
		t.Fatalf("existingCount = %d, want 3", existingCount)
	}

	// 'global_mcp' accepts 'confirmed' and 'excluded'.
	for _, s := range []struct{ key, state string }{
		{"host-notify", "confirmed"},
		{"rogue-mcp", "excluded"},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
			VALUES ($1, 'global_mcp', $2, $3, $4, 'mcpuser')
		`, machineID, s.key, s.state, now); err != nil {
			t.Fatalf("insert global_mcp %s/%s: %v", s.key, s.state, err)
		}
	}

	// 'global_mcp' must still reject 'detected' (only 'repository' allows 'detected').
	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
		VALUES ($1, 'global_mcp', 'pending-mcp', 'detected', $2, 'mcpuser')
	`, machineID, now); err == nil {
		t.Fatal("expected CHECK violation for global_mcp with state='detected'")
	}

	// Unknown kind must still be rejected.
	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
		VALUES ($1, 'unknown_kind', 'x', 'confirmed', $2, 'mcpuser')
	`, machineID, now); err == nil {
		t.Fatal("expected CHECK violation for unknown inventory kind")
	}

	// Idempotent rerun of 000074 SQL body (single-transaction safe).
	body, err := fs.ReadFile(migrations.FS, "000074_global_mcp_inventory_choice.sql")
	if err != nil {
		t.Fatalf("read 000074: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000074 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000074: %v", err)
	}

	var storedState string
	if err := pool.QueryRow(ctx, `
		SELECT state FROM inventory_choices
		WHERE machine_id = $1 AND kind = 'global_mcp' AND key = 'host-notify'
	`, machineID).Scan(&storedState); err != nil {
		t.Fatalf("query stored global_mcp choice: %v", err)
	}
	if storedState != "confirmed" {
		t.Fatalf("storedState = %q, want confirmed", storedState)
	}
}
