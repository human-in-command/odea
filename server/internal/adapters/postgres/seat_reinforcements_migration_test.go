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

func TestSeatReinforcementsMigration000184(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000184_")); err != nil {
		t.Fatalf("migrate pre-000184: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'block') RETURNING id`, structure)
	thread := seed.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, seed.claude, seed.user)
	request := seed.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content) VALUES ($1, $2, 'request', $3, 'help') RETURNING id`, thread, seed.user, seed.claude)
	action := seed.id(`INSERT INTO actions (type, requester_kind, requester_handle, depth) VALUES ($1, 'operator', 'Odea', 1) RETURNING id`, domain.ActionTypeSessionSpawn)
	session := seed.id(`INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 'aaaaa', 'claude', 'push') RETURNING id`, seed.claude)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000184: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000184_seat_reinforcements.sql")
	if err != nil {
		t.Fatalf("read 000184: %v", err)
	}
	pgExec(t, ctx, pool, string(body))

	refused := func(name, query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	insertLaunch := `INSERT INTO crew_launches (action_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint, calling_request_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	refused("bad plan_object", insertLaunch, action, crew, structure, 1, "crew", "desk", "reinforce_at", request)
	refused("empty plan_key", insertLaunch, action, crew, structure, 1, "seat", "", "reinforce_at", request)
	refused("missing version", insertLaunch, action, crew, structure, 2, "seat", "desk", "reinforce_at", request)
	pgExec(t, ctx, pool, insertLaunch, action, crew, structure, 1, "seat", "desk", "reinforce_at", request)
	refused("duplicate action_id", insertLaunch, action, crew, structure, 1, "seat", "desk", "reinforce_at", request)

	insertAlert := `INSERT INTO seat_reinforcement_alerts (crew_id, seat_key, reason, told_at, told_session_id, last_request_id) VALUES ($1, $2, $3, now(), $4, $5)`
	refused("bad alert reason", insertAlert, crew, "desk", "unknown", session, request)
	refused("empty alert seat", insertAlert, crew, "", "no_place", session, request)
	pgExec(t, ctx, pool, insertAlert, crew, "desk", "no_place", session, request)
	pgExec(t, ctx, pool, `INSERT INTO seat_reinforcement_alerts (crew_id, seat_key, reason, told_at, told_session_id, last_request_id)
		VALUES ($1, 'desk', 'observed', now(), NULL, $2)
		ON CONFLICT (crew_id, seat_key) DO UPDATE SET reason = EXCLUDED.reason, told_at = EXCLUDED.told_at, last_request_id = EXCLUDED.last_request_id`, crew, request)
	if count := seed.id(`SELECT count(*) FROM seat_reinforcement_alerts WHERE crew_id = $1 AND seat_key = 'desk' AND reason = 'observed' AND last_request_id = $2`, crew, request); count != 1 {
		t.Errorf("updated alert count = %d, want 1", count)
	}

	hold := seed.id(`INSERT INTO seat_holds (crew_id, seat_key, action_id, started_at, idle_since) VALUES ($1, 'desk', $2, now(), now()) RETURNING id`, crew, action)
	if hold <= 0 {
		t.Errorf("expected seat_holds.idle_since insert to succeed")
	}

	for _, name := range []string{
		"chk_crew_launches_plan_object",
		"chk_crew_launches_plan_key",
		"chk_crew_launches_plan_constraint",
		"chk_seat_reinforcement_alerts_seat_key",
		"chk_seat_reinforcement_alerts_reason",
	} {
		if count := seed.id(`SELECT count(*) FROM pg_constraint WHERE conname = $1`, name); count != 1 {
			t.Errorf("constraint %s count = %d, want 1", name, count)
		}
	}
}
