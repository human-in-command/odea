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

func TestRepositoryApprovalRequestsMigration000069(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000069_")); err != nil {
		t.Fatalf("migrate pre-000069: %v", err)
	}

	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	var userID, machineID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('proposer', 'Proposer', 'proposer@example.test', TRUE, $1) RETURNING id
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
		{"repository", "/srv/work/existing", "confirmed"},
		{"repository", "/srv/work/hidden", "excluded"},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
			VALUES ($1, $2, $3, $4, $5, 'seed')
		`, machineID, s.kind, s.key, s.state, now); err != nil {
			t.Fatalf("seed choice %s/%s: %v", s.kind, s.key, err)
		}
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000069: %v", err)
	}

	// Existing rows stay intact with NULL requested_at and requested_name.
	var reqAt *time.Time
	var reqName *string
	if err := pool.QueryRow(ctx, `
		SELECT requested_at, requested_name
		FROM inventory_choices
		WHERE machine_id = $1 AND kind = 'repository' AND key = '/srv/work/existing'
	`, machineID).Scan(&reqAt, &reqName); err != nil {
		t.Fatalf("query existing row: %v", err)
	}
	if reqAt != nil || reqName != nil {
		t.Fatalf("expected NULL requested_at/requested_name on existing row, got (%v, %v)", reqAt, reqName)
	}

	// kind='repository' with state='detected' and optional requested_name/requested_at succeeds.
	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by, requested_at, requested_name)
		VALUES ($1, 'repository', '/srv/work/proposed', 'detected', $2, 'dev@devbox', $2, 'Proposed App')
	`, machineID, now); err != nil {
		t.Fatalf("insert detected repository choice: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by, requested_at, requested_name)
		VALUES ($1, 'repository', '/srv/work/maxname', 'detected', $2, 'dev@devbox', $2, $3)
	`, machineID, now, strings.Repeat("a", 200)); err != nil {
		t.Fatalf("insert 200-char requested_name: %v", err)
	}

	// 'detected' on a root must be rejected.
	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by)
		VALUES ($1, 'root', '/srv/work/detected', 'detected', $2, 'dev@devbox')
	`, machineID, now); err == nil {
		t.Fatal("expected CHECK violation for root with state='detected'")
	}

	// Empty or >200-char requested_name must be rejected.
	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by, requested_name)
		VALUES ($1, 'repository', '/srv/work/emptyname', 'detected', $2, 'dev@devbox', '')
	`, machineID, now); err == nil {
		t.Fatal("expected CHECK violation for empty requested_name")
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO inventory_choices (machine_id, kind, key, state, decided_at, decided_by, requested_name)
		VALUES ($1, 'repository', '/srv/work/longname', 'detected', $2, 'dev@devbox', $3)
	`, machineID, now, strings.Repeat("a", 201)); err == nil {
		t.Fatal("expected CHECK violation for 201-char requested_name")
	}

	// Idempotent rerun of 000069 SQL body.
	body, err := fs.ReadFile(migrations.FS, "000069_repository_approval_requests.sql")
	if err != nil {
		t.Fatalf("read 000069: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000069 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000069: %v", err)
	}

	var storedName string
	if err := pool.QueryRow(ctx, `
		SELECT requested_name
		FROM inventory_choices
		WHERE machine_id = $1 AND kind = 'repository' AND key = '/srv/work/proposed'
	`, machineID).Scan(&storedName); err != nil || storedName != "Proposed App" {
		t.Fatalf("post-rerun requested_name = (%q, %v), want 'Proposed App'", storedName, err)
	}
}
