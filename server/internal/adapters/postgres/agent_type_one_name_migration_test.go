package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestAgentTypeOneNameMigration000080 verifies that 000080 renames the former
// agent types, leaves a user-less "humain" row without a user, changes nothing
// on a second run and refuses the former names afterwards.
func TestAgentTypeOneNameMigration000080(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000080_")); err != nil {
		t.Fatalf("migrate pre-000080: %v", err)
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var userID, machineID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('nameuser', 'Name User', 'name@example.test', TRUE, $1) RETURNING id
	`, now).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	cases := []struct {
		name, before, after string
		userID              *int64
	}{
		{"person", "human", "human", &userID},
		{"visitor", "invite", "guest", nil},
		{"visitor-case", " Invite", "guest", nil},
		{"lookalike", "humain", "agent", nil},
		{"lookalike-case", "Humain", "agent", nil},
		{"worker", "claude-code", "claude-code", nil},
	}
	for _, c := range cases {
		if _, err := pool.Exec(ctx, `
			INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, $2, $3, 'demo', $4)
		`, machineID, c.before, c.name, c.userID); err != nil {
			t.Fatalf("seed agent %s: %v", c.name, err)
		}
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000080: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000080_agent_type_one_name.sql")
	if err != nil {
		t.Fatalf("read 000080: %v", err)
	}
	// xmin changes when a row is rewritten: a second run must rewrite none.
	versions := func() string {
		var out string
		if err := pool.QueryRow(ctx, `SELECT string_agg(xmin::text, ',' ORDER BY id) FROM agents`).Scan(&out); err != nil {
			t.Fatalf("read row versions: %v", err)
		}
		return out
	}
	before := versions()
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000080: %v", err)
	}
	if after := versions(); after != before {
		t.Fatalf("second run rewrote rows: %s then %s", before, after)
	}

	for _, c := range cases {
		var agentType string
		var owner *int64
		if err := pool.QueryRow(ctx, `SELECT agent_type, user_id FROM agents WHERE name = $1`, c.name).Scan(&agentType, &owner); err != nil {
			t.Fatalf("read agent %s: %v", c.name, err)
		}
		if agentType != c.after || (owner == nil) != (c.userID == nil) {
			t.Errorf("%s: agent_type = %q, user_id = %v; want %q, %v", c.name, agentType, owner, c.after, c.userID)
		}
	}

	for _, former := range []string{"invite", "humain", " INVITE "} {
		if _, err := pool.Exec(ctx, `UPDATE agents SET agent_type = $1 WHERE name = 'worker'`, former); err == nil {
			t.Errorf("agent_type %q: expected CHECK violation", former)
		}
	}
}
