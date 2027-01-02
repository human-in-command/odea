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

func TestWakeupTargetsMigration000178(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000178_")); err != nil {
		t.Fatalf("migrate pre-000178: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	sess := seed.session(seed.claude, "", nil)
	lineage := seed.id(`INSERT INTO session_lineages (current_session_id) VALUES ($1) RETURNING id`, sess)
	pgExec(t, ctx, pool, `UPDATE sessions SET lineage_id = $2 WHERE id = $1`, sess, lineage)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Help', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'observe') RETURNING id`, structure)
	thread := seed.id(`INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id) VALUES ('Wakeups', $1, $2, now(), now(), 'personal', $3) RETURNING id`, seed.claude, sess, seed.user)

	activeID := seed.id(`
		INSERT INTO wakeups (thread_id, number, body, first_fire_at, interval_seconds, ends_at, next_fire_at, set_by_agent, set_by_session, state)
		VALUES ($1, 1, 'Active', now(), 3600, now() + interval '1 day', now() + interval '1 hour', $2, $3, 'active')
		RETURNING id
	`, thread, seed.claude, sess)
	endedID := seed.id(`
		INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, finished_at, end_reason, set_by_agent, set_by_session, state)
		VALUES ($1, 2, 'Ended', now() - interval '2 hours', now() - interval '1 hour', NULL, now() - interval '1 hour', 'completed', $2, $3, 'done')
		RETURNING id
	`, thread, seed.claude, sess)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000178: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000178_wakeup_targets.sql")
	if err != nil {
		t.Fatalf("read 000178: %v", err)
	}
	pgExec(t, ctx, pool, string(body))

	for _, id := range []int64{activeID, endedID} {
		kept := seed.id(`
			SELECT count(*) FROM wakeups
			WHERE id = $1 AND ends_at IS NOT NULL AND target_crew_id IS NULL AND target_seats IS NULL AND target_lineage_id IS NULL
		`, id)
		if kept != 1 {
			t.Errorf("existing wakeup %d altered by 000178", id)
		}
	}

	pgExec(t, ctx, pool, `
		INSERT INTO wakeups (thread_id, number, body, first_fire_at, interval_seconds, ends_at, next_fire_at, set_by_agent, set_by_session, target_crew_id, target_seats)
		VALUES ($1, 3, 'Endless seat', now(), 3600, NULL, now() + interval '1 hour', $2, $3, $4, ARRAY['desk'])
	`, thread, seed.claude, sess, crew)
	pgExec(t, ctx, pool, `
		INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, set_by_session, target_lineage_id)
		VALUES ($1, 4, 'Self', now(), now() + interval '1 hour', now() + interval '1 hour', $2, $3, $4)
	`, thread, seed.claude, sess, lineage)

	refused := func(name, wantConstraint, query string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, query, args...)
		if err == nil {
			t.Errorf("%s should be refused", name)
			return
		}
		if !strings.Contains(err.Error(), wantConstraint) {
			t.Errorf("%s failed with %v, want constraint %q", name, err, wantConstraint)
		}
	}
	refused("both seats and lineage", "wakeups_target_exclusive_check", `INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, target_crew_id, target_seats, target_lineage_id) VALUES ($1, 5, 'bad', now(), NULL, now() + interval '1 hour', $2, $3, ARRAY['desk'], $4)`, thread, seed.claude, crew, lineage)
	refused("empty target_seats", "wakeups_target_seats_crew_check", `INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, target_crew_id, target_seats) VALUES ($1, 6, 'bad', now(), NULL, now() + interval '1 hour', $2, $3, ARRAY[]::text[])`, thread, seed.claude, crew)
	refused("seats without crew", "wakeups_target_seats_crew_check", `INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, target_seats) VALUES ($1, 7, 'bad', now(), NULL, now() + interval '1 hour', $2, ARRAY['desk'])`, thread, seed.claude)
	refused("crew without seats", "wakeups_target_seats_crew_check", `INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, target_crew_id) VALUES ($1, 8, 'bad', now(), NULL, now() + interval '1 hour', $2, $3)`, thread, seed.claude, crew)
	refused("ends_at before first_fire_at", "wakeups_ends_at_after_first_fire_check", `INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent) VALUES ($1, 9, 'bad', now(), now() - interval '1 minute', now() + interval '1 hour', $2)`, thread, seed.claude)
}
