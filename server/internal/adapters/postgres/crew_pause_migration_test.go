package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

func TestCrewPauseMigration000182(t *testing.T) {
	pool := testpg.NewDatabaseBeforeMigration(t, "000182_")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	seed := newLineageSeed(t, ctx, pool)
	holder := seed.session(seed.claude, "", nil)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'block') RETURNING id`, structure)
	thread := seed.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, seed.claude, seed.user)
	wakeup := seed.id(`INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, set_at, state)
		VALUES ($1, 1, 'Check queue', now() + interval '1 hour', now() + interval '1 hour', now() + interval '1 hour', $2, now(), 'active') RETURNING id`, thread, seed.claude)
	handoff := seed.id(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, requested_at, due_at)
		VALUES ($1, $2, 'handoff_note', 'human', 'owner', $3, now(), now() + interval '1 hour') RETURNING id`, holder, seed.claude, seed.user)

	if err := postgres.MigrateFromFS(ctx, pool, migrationsThrough(t, "000182_")); err != nil {
		t.Fatalf("migrate 000182: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000182_crew_pause.sql")
	if err != nil {
		t.Fatalf("read 000182: %v", err)
	}
	pgExec(t, ctx, pool, string(body))

	var crewPaused, wakeupPaused, handoffWaiting int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM crews WHERE id = $1 AND paused_at IS NOT NULL`, crew).Scan(&crewPaused); err != nil || crewPaused != 0 {
		t.Errorf("existing crew paused: %d, %v", crewPaused, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM wakeups WHERE id = $1 AND paused_at IS NOT NULL`, wakeup).Scan(&wakeupPaused); err != nil || wakeupPaused != 0 {
		t.Errorf("existing wakeup paused: %d, %v", wakeupPaused, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM handoffs WHERE id = $1 AND (wait_cause IS NOT NULL OR waiting_since IS NOT NULL)`, handoff).Scan(&handoffWaiting); err != nil || handoffWaiting != 0 {
		t.Errorf("existing handoff waiting: %d, %v", handoffWaiting, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE crews SET paused_by_seat = 'lead' WHERE id = $1`, crew); err == nil {
		t.Error("crew paused_by_seat without paused_at was accepted")
	}
	pgExec(t, ctx, pool, `UPDATE crews SET paused_at = now(), paused_by_seat = 'lead' WHERE id = $1`, crew)

	if _, err := pool.Exec(ctx, `INSERT INTO crew_seat_absences (crew_id, seat_key, absent_since) VALUES ($1, '', now())`, crew); err == nil {
		t.Error("empty seat_key was accepted")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO crew_seat_absences (crew_id, seat_key, absent_since, pause_lifted, lifted_at) VALUES ($1, 'dev', now(), FALSE, now())`, crew); err == nil {
		t.Error("unlifted absence with lifted_at was accepted")
	}
	for _, constraintName := range []string{"crew_seat_absences_seat_key_check", "crew_seat_absences_lift_pair_check"} {
		if got := seed.id(`SELECT count(*) FROM pg_constraint WHERE conrelid = 'crew_seat_absences'::regclass AND conname = $1`, constraintName); got != 1 {
			t.Errorf("constraint %q count = %d, want 1", constraintName, got)
		}
	}
	if dupIdx := seed.id(`SELECT count(*) FROM pg_indexes WHERE tablename = 'crew_seat_absences' AND indexname = 'ix_crew_seat_absences_crew'`); dupIdx != 0 {
		t.Errorf("redundant ix_crew_seat_absences_crew still exists: %d", dupIdx)
	}
	pgExec(t, ctx, pool, `INSERT INTO crew_seat_absences (crew_id, seat_key, absent_since) VALUES ($1, 'dev', now())`, crew)

	if _, err := pool.Exec(ctx, `UPDATE wakeups SET paused_by_seat = 'lead' WHERE id = $1`, wakeup); err == nil {
		t.Error("wakeup paused_by_seat without paused_at was accepted")
	}
	pgExec(t, ctx, pool, `UPDATE wakeups SET paused_at = now(), paused_by_seat = 'lead', missed_due_at = now() WHERE id = $1`, wakeup)

	if _, err := pool.Exec(ctx, `UPDATE handoffs SET wait_cause = 'mystery' WHERE id = $1`, handoff); err == nil {
		t.Error("unknown handoff wait_cause was accepted")
	}
	pgExec(t, ctx, pool, `UPDATE handoffs SET wait_cause = 'levels_unread', waiting_since = now() WHERE id = $1`, handoff)

	pgExec(t, ctx, pool, `INSERT INTO messages (thread_id, owner_user_id, kind, content, event) VALUES ($1, $2, 'system', 'Crew paused', 'crew_paused')`, thread, seed.user)
	if _, err := pool.Exec(ctx, `INSERT INTO messages (thread_id, owner_user_id, kind, content, event) VALUES ($1, $2, 'system', 'Unknown', 'mystery')`, thread, seed.user); err == nil {
		t.Error("unknown message event was accepted")
	}

	pgExec(t, ctx, pool, `DELETE FROM crews WHERE id = $1`, crew)
	if kept := seed.id(`SELECT count(*) FROM crew_seat_absences`); kept != 0 {
		t.Errorf("absence outlived its crew: %d", kept)
	}
}
