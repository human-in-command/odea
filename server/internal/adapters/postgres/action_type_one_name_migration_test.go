package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

// TestActionTypeOneNameMigration000087 verifies that 000087 renames the former
// action types, cancels the unfinished ones instead of waking them, changes
// nothing on a second run and refuses the former names afterwards.
func TestActionTypeOneNameMigration000087(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000087_")); err != nil {
		t.Fatalf("migrate pre-000087: %v", err)
	}

	seedID := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v", err)
		}
		return id
	}
	userID := seedID(`INSERT INTO users (login, display_name, email) VALUES ('at-owner', 'AT Owner', 'at@example.test') RETURNING id`)
	machineID := seedID(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seedID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'worker', 'claude-code', 'demo') RETURNING id`, machineID)
	sessionID := seedID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 'at001', 'claude', 'push') RETURNING id`, agentID)

	seedAction := func(typ, state string) int64 {
		t.Helper()
		return seedID(`
			INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters)
			VALUES ($1, $2, 'operator', 'op@box', 1, $3, '{}'::jsonb) RETURNING id
		`, typ, sessionID, state)
	}
	cases := []struct{ former, full string }{
		{"launch", domain.ActionTypeSessionSpawn},
		{"spawn", domain.ActionTypeSessionSpawn},
		{"lancement", domain.ActionTypeSessionSpawn},
		{"terminate", domain.ActionTypeSessionTerminate},
		{"terminer", domain.ActionTypeSessionTerminate},
		{"end", domain.ActionTypeSessionTerminate},
		{"effort", domain.ActionTypeSessionEffortSet},
		{"browse", domain.ActionTypeHostFSBrowse},
		{"compact", domain.ActionTypeSessionCompact},
		{"compacter", domain.ActionTypeSessionCompact},
		{"permission", domain.ActionTypeSessionPermission},
	}
	type row struct {
		id           int64
		full, before string
	}
	var rows []row
	for _, c := range cases {
		for _, state := range []string{"requested", "in_progress", "done"} {
			rows = append(rows, row{id: seedAction(c.former, state), full: c.full, before: state})
		}
	}
	waiting := seedAction(domain.ActionTypePermissionWait, "requested")

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000087: %v", err)
	}

	for _, r := range rows {
		var typ, state, reason string
		var finished bool
		if err := pool.QueryRow(ctx, `
			SELECT type, state, finished_at IS NOT NULL, COALESCE(result->>'reason', '') FROM actions WHERE id = $1
		`, r.id).Scan(&typ, &state, &finished, &reason); err != nil {
			t.Fatalf("read action %d: %v", r.id, err)
		}
		wantState, wantReason := r.before, ""
		if r.before != "done" {
			wantState, wantReason = "cancelled", "former_action_type"
		}
		if typ != r.full || state != wantState || reason != wantReason || finished != (r.before != "done") {
			t.Errorf("action %d (%s): type=%q state=%q finished=%v reason=%q, want %q %q", r.id, r.before, typ, state, finished, reason, r.full, wantState)
		}
	}
	var waitingState string
	if err := pool.QueryRow(ctx, `SELECT state FROM actions WHERE id = $1`, waiting).Scan(&waitingState); err != nil || waitingState != "requested" {
		t.Fatalf("permission wait state = %q, %v; want requested", waitingState, err)
	}

	claimed, err := postgres.NewOrchestrationRepo(pool).ClaimPendingActionsForMachine(ctx, machineID, 100)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if len(claimed) != 0 {
		t.Fatalf("an action stored under a former name was woken: %+v", claimed)
	}

	found, err := postgres.NewOrchestrationRepo(pool).GetSessionLastSpawnAction(ctx, sessionID)
	if err != nil || found == nil || found.Type != domain.ActionTypeSessionSpawn {
		t.Fatalf("spawn stored under a former name: %+v, %v", found, err)
	}

	body, err := fs.ReadFile(migrations.FS, "000087_action_type_one_name.sql")
	if err != nil {
		t.Fatalf("read 000087: %v", err)
	}
	// xmin changes when a row is rewritten: a second run must rewrite none.
	versions := func() string {
		var out string
		if err := pool.QueryRow(ctx, `SELECT string_agg(xmin::text, ',' ORDER BY id) FROM actions`).Scan(&out); err != nil {
			t.Fatalf("read row versions: %v", err)
		}
		return out
	}
	before := versions()
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000087: %v", err)
	}
	if after := versions(); after != before {
		t.Fatalf("second run rewrote rows: %s then %s", before, after)
	}

	insert := `INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth) VALUES ($1, $2, 'operator', 'op@box', 1)`
	for _, c := range cases {
		if _, err := pool.Exec(ctx, insert, c.former, sessionID); err == nil {
			t.Errorf("former name %q accepted after 000087", c.former)
		}
	}
	for _, typ := range domain.AllActionTypes() {
		if _, err := pool.Exec(ctx, insert, typ, sessionID); err != nil {
			t.Errorf("listed type %q refused: %v", typ, err)
		}
	}
}
