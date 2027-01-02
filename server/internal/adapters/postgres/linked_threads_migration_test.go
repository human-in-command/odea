package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestLinkedThreadsMigration000179(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000179_")); err != nil {
		t.Fatalf("migrate pre-000179: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'observe') RETURNING id`, structure)
	thread := func() int64 {
		return seed.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Orders', $1, 'personal', $2) RETURNING id`, seed.claude, seed.user)
	}
	opened, linked, drawn := thread(), thread(), thread()
	pgExec(t, ctx, pool, `INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key) VALUES ($1, $2, $3, 1, 'thread', 'daily')`, opened, crew, structure)
	pgExec(t, ctx, pool, `INSERT INTO structure_observations (crew_id, structure_id, version_number, gesture, verdict, reason, author_party, thread_id, created_at)
		VALUES ($1, $2, 1, 'wake', 'yes', 'foreseen', 'owner', $3, now())`, crew, structure, opened)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000179: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000179_linked_threads.sql")
	if err != nil {
		t.Fatalf("read 000179: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if kept := seed.id(`SELECT count(*) FROM crew_threads ct JOIN structure_observations o ON o.thread_id = ct.thread_id WHERE ct.thread_id = $1 AND ct.linked_at IS NULL AND NOT o.is_from_move`, opened); kept != 1 {
		t.Error("a thread opened by the structure is read as linked, or its observation as a gap of the move")
	}

	refused := func(name, query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	link := `INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, linked_at) VALUES ($1, $2, $3, 1, $4, 'orders', now())`
	refused("a linked temporary thread", link, drawn, crew, structure, "template")
	pgExec(t, ctx, pool, link, linked, crew, structure, "thread")
	reader := `INSERT INTO crew_thread_readers (thread_id, party, seat_key) VALUES ($1, $2, $3)`
	refused("the owner as a reader", reader, linked, "owner", "")
	refused("a seat without its key", reader, linked, "seat", "")
	refused("an agent with a seat key", reader, linked, "owner_agents", "desk")
	refused("a reader of a thread without a crew", reader, drawn, "outside", "")
	pgExec(t, ctx, pool, reader, linked, "seat", "desk")
	refused("the same reader twice", reader, linked, "seat", "desk")
	pgExec(t, ctx, pool, reader, linked, "outside", "")
}
