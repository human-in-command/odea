package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestDecideGlobalMCP(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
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
	repo := postgres.NewUIRepo(pool)

	count := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM inventory_choices WHERE machine_id = $1 AND kind = 'global_mcp'
		`, machineID).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}
	write := func(key, state string, seen *int) {
		t.Helper()
		err := repo.DecideGlobalMCP(ctx, machineID, state, now, "mcpuser",
			func(existing map[string]string, _ []string, _ *[]string) (string, bool, error) {
				*seen = len(existing)
				return key, false, nil
			})
		if err != nil {
			t.Fatalf("decide %s/%s: %v", key, state, err)
		}
	}
	remove := func(key string) error {
		return repo.DecideGlobalMCP(ctx, machineID, "removed", now, "mcpuser",
			func(map[string]string, []string, *[]string) (string, bool, error) {
				return key, true, nil
			})
	}

	// First decision sees no existing row; the second sees the first.
	var seen int
	write("alpha", "confirmed", &seen)
	if seen != 0 {
		t.Fatalf("first decision saw %d existing rows, want 0", seen)
	}
	write("beta", "excluded", &seen)
	if seen != 1 || count() != 2 {
		t.Fatalf("second decision saw %d existing rows, count=%d; want 1 and 2", seen, count())
	}

	// A decider refusal rolls back and writes nothing.
	refusal := errors.New("refused")
	if err := repo.DecideGlobalMCP(ctx, machineID, "confirmed", now, "mcpuser",
		func(map[string]string, []string, *[]string) (string, bool, error) {
			return "gamma", false, refusal
		}); !errors.Is(err, refusal) {
		t.Fatalf("decider error = %v, want the refusal", err)
	}
	if count() != 2 {
		t.Fatalf("count after refusal = %d, want 2", count())
	}
	var refused int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM inventory_choices WHERE machine_id = $1 AND kind = 'global_mcp' AND key = 'gamma'
	`, machineID).Scan(&refused); err != nil || refused != 0 {
		t.Fatalf("refused key stored: count=%d err=%v, want 0", refused, err)
	}

	// Remove one of several rows, then the last one, then an unknown name.
	if err := remove("beta"); err != nil || count() != 1 {
		t.Fatalf("remove one of several: err=%v count=%d, want nil and 1", err, count())
	}
	if err := remove("alpha"); err != nil || count() != 0 {
		t.Fatalf("remove the last: err=%v count=%d, want nil and 0", err, count())
	}
	if err := remove("never-seen"); err != nil || count() != 0 {
		t.Fatalf("remove unknown: err=%v count=%d, want nil and 0", err, count())
	}
}
