package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestSeatWaitsMigration000180(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000180_")); err != nil {
		t.Fatalf("migrate pre-000180: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	holder := seed.session(seed.claude, "", nil)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'block') RETURNING id`, structure)
	change := seed.id(`INSERT INTO structure_changes (structure_id, version_number, gesture) VALUES ($1, 1, 'install') RETURNING id`, structure)
	pgExec(t, ctx, pool, `INSERT INTO structure_change_crews (change_id, crew_id, mode) VALUES ($1, $2, 'block')`, change, crew)
	thread := seed.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, seed.claude, seed.user)
	message := seed.id(`INSERT INTO messages (thread_id, author_agent, kind, content, owner_user_id) VALUES ($1, $2, 'request', 'Answer the customer', $3) RETURNING id`, thread, seed.gemini, seed.user)
	request := seed.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, message, seed.claude, holder)
	agreement := seed.id(`INSERT INTO crew_agreements (crew_id, structure_id, version_number, gesture, asker_session_id, request, why, created_at)
		VALUES ($1, $2, 1, 'close_thread', $3, 'kept', 'not foreseen', now()) RETURNING id`, crew, structure, holder)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000180: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000180_seat_waits.sql")
	if err != nil {
		t.Fatalf("read 000180: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if kept := seed.id(`SELECT count(*) FROM seat_waits`); kept != 0 {
		t.Errorf("the migration made %d waits up", kept)
	}

	isKept := func(request, agreement, change *int64, ready, seat *string) bool {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO seat_waits (crew_id, request_status_id, agreement_id, change_id, ready_seat_key, seat_key, asked_at)
			VALUES ($1, $2, $3, $4, $5, $6, now())`, crew, request, agreement, change, ready, seat)
		return err == nil
	}
	seat, ready := "office", "billing"
	if !isKept(&request, nil, nil, nil, &seat) || !isKept(nil, &agreement, nil, nil, nil) || !isKept(nil, nil, &change, &ready, &seat) {
		t.Error("a request, an agreement or an expected seat is refused")
	}
	if isKept(&request, nil, nil, nil, &seat) || isKept(nil, &agreement, nil, nil, &seat) || isKept(nil, nil, &change, &ready, &seat) {
		t.Error("one thing waits twice")
	}
	other := "welcome"
	if isKept(nil, nil, nil, nil, &seat) || isKept(nil, nil, &change, nil, &seat) || isKept(&request, &agreement, nil, nil, &seat) || isKept(nil, nil, nil, &other, &seat) {
		t.Error("a wait for nothing, or for two things, is accepted")
	}
	pgExec(t, ctx, pool, `DELETE FROM request_statuses WHERE id = $1`, request)
	if kept := seed.id(`SELECT count(*) FROM seat_waits WHERE request_status_id IS NOT NULL`); kept != 0 {
		t.Error("a wait outlives its request")
	}
}
