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

func TestWaitingCrewChangesMigration000177(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000177_")); err != nil {
		t.Fatalf("migrate pre-000177: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'observe') RETURNING id`, structure)
	change := func(gesture, state string) int64 {
		changed := seed.id(`INSERT INTO structure_changes (structure_id, version_number, gesture, state) VALUES ($1, 1, $2, $3) RETURNING id`, structure, gesture, state)
		pgExec(t, ctx, pool, `INSERT INTO structure_change_crews (change_id, crew_id, mode) VALUES ($1, $2, 'observe')`, changed, crew)
		return changed
	}
	applied, asked := change("switch_mode", "applied"), change("remove", "pending")
	lineage := seed.id(`INSERT INTO session_lineages (current_session_id) VALUES ($1) RETURNING id`, seed.session(seed.claude, "", nil))
	hold := seed.id(`INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at) VALUES ($1, 'desk', $2, now()) RETURNING id`, crew, lineage)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000177: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000177_waiting_crew_changes.sql")
	if err != nil {
		t.Fatalf("read 000177: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if settled := seed.id(`SELECT count(*) FROM structure_change_crews WHERE change_id = $1 AND state = 'applied' AND settled_at IS NOT NULL`, applied); settled != 1 {
		t.Error("a change that applied has no state")
	}
	if untouched := seed.id(`SELECT count(*) FROM structure_change_crews WHERE change_id = $1 AND state IS NULL AND settled_at IS NULL`, asked); untouched != 1 {
		t.Error("a request took a state")
	}
	if kept := seed.id(`SELECT count(*) FROM seat_holds WHERE id = $1 AND stops_since IS NULL AND ended_at IS NULL`, hold); kept != 1 {
		t.Error("the migration touched a place")
	}

	refused := func(name, query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	first, second := change("validate", "applied"), change("replace", "applied")
	settle := `UPDATE structure_change_crews SET state = $2, settled_at = CASE WHEN $2::text = 'waiting' THEN NULL ELSE now() END WHERE change_id = $1`
	for _, state := range domain.AllCrewChangeStates() {
		pgExec(t, ctx, pool, settle, first, string(state))
	}
	refused("an unknown state", settle, first, "late")
	refused("a settled change without its date", `UPDATE structure_change_crews SET settled_at = NULL WHERE change_id = $1`, first)
	pgExec(t, ctx, pool, settle, first, "waiting")
	refused("a second change that waits in one crew", settle, second, "waiting")

	ready := `INSERT INTO structure_change_seats (change_id, crew_id, hold_id, seat_key, asked_at, said_by_session) VALUES ($1, $2, $3, 'desk', now(), $4)`
	refused("a seat of a crew that the change does not touch", ready, first, crew+1, hold, nil)
	refused("a place that does not exist", ready, first, crew, hold+1, nil)
	pgExec(t, ctx, pool, ready, first, crew, hold, nil)
	refused("the same place twice", ready, first, crew, hold, nil)
	refused("a session that spoke without being ready", `UPDATE structure_change_seats SET said_by_session = (SELECT min(id) FROM sessions)`)
}
