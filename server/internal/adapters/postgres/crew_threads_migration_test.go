package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestCrewThreadsMigration000170(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000170_")); err != nil {
		t.Fatalf("migrate pre-000170: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'observe') RETURNING id`, structure)
	opened := `INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Day to day', $1, 'personal', $2) RETURNING id`
	authored := seed.id(opened, seed.claude, seed.user)
	woken := `INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent) VALUES ($1, $2, 'Look', now(), now(), now(), $3) RETURNING id`
	seed.id(woken, authored, 1, seed.claude)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000170: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000170_crew_threads.sql")
	if err != nil {
		t.Fatalf("read 000170: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if kept := seed.id(`SELECT count(*) FROM threads t JOIN wakeups w ON w.thread_id = t.id WHERE t.created_by = $1 AND w.set_by_agent = $1`, seed.claude); kept != 1 {
		t.Error("the migration changed an author")
	}

	standing, next := seed.id(opened, nil, seed.user), seed.id(opened, nil, seed.user)
	wakeup := seed.id(woken, standing, 1, nil)
	refused := func(name, query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	origin := `INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, opened_by_seat) VALUES ($1, $2, $3, $4, $5, 'daily', $6)`
	refused("a thread of a seat", origin, standing, crew, structure, 1, "seat", nil)
	refused("a standing thread opened by a seat", origin, standing, crew, structure, 1, "thread", "desk")
	refused("a missing version", origin, standing, crew, structure, 2, "thread", nil)
	pgExec(t, ctx, pool, origin, standing, crew, structure, 1, "thread", nil)
	refused("the same standing thread twice", origin, next, crew, structure, 1, "thread", nil)
	pgExec(t, ctx, pool, `UPDATE crew_threads SET left_plan_at = now() WHERE thread_id = $1`, standing)
	pgExec(t, ctx, pool, origin, next, crew, structure, 1, "thread", nil)
	pgExec(t, ctx, pool, `INSERT INTO crew_wakeups (wakeup_id, crew_id, structure_id, version_number, plan_object, plan_key, plan_constraint) VALUES ($1, $2, $3, 1, 'thread', 'daily', 'wakeups')`, wakeup, crew, structure)

	document := seed.id(`INSERT INTO decks (thread_id, title, owner_agent) VALUES ($1, 'Rules', $2) RETURNING id`, authored, seed.claude)
	pgExec(t, ctx, pool, `INSERT INTO crew_thread_pins (thread_id, document_key, document_id, structure_id, version_number, pinned_at) VALUES ($1, 'rules', $2, $3, 1, now())`, next, document, structure)
	pgExec(t, ctx, pool, `INSERT INTO crew_documents (crew_id, document_key, document_id) VALUES ($1, 'rules', $2)`, crew, document)
	pgExec(t, ctx, pool, `DELETE FROM decks WHERE id = $1`, document)
	if left := seed.id(`SELECT (SELECT count(*) FROM crew_thread_pins) + (SELECT count(*) FROM crew_documents)`); left != 0 {
		t.Errorf("%d pins of an erased document are left", left)
	}
}
