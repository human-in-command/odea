package postgres_test

import (
	"context"
	"io/fs"
	"maps"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestStructuresMigration000162(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000162_")); err != nil {
		t.Fatalf("migrate pre-000162: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	lineage := func() int64 {
		session := seed.session(seed.claude, "", nil)
		id := seed.id(`INSERT INTO session_lineages (current_session_id) VALUES ($1) RETURNING id`, session)
		pgExec(t, ctx, pool, `UPDATE sessions SET lineage_id = $2 WHERE id = $1`, session, id)
		return id
	}
	first, second := lineage(), lineage()
	before := lineagesBySession(t, ctx, pool)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000162: %v", err)
	}
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	body, err := fs.ReadFile(migrations.FS, "000162_structures.sql")
	if err != nil {
		t.Fatalf("read 000162: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if after := lineagesBySession(t, ctx, pool); !maps.Equal(before, after) {
		t.Fatalf("the migration changed the lineages: %v, then %v", before, after)
	}

	refused := func(name, query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	refused("a second version 1", `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	refused("a version 0", `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 0, 'Support', 'Answers customers', '{}')`, structure)
	position := `INSERT INTO structure_positions (structure_id, block_kind, block_key, x, y) VALUES ($1, $2, 'desk', $3::float8, 0)`
	refused("a position that is not a number", position, structure, "seat", "NaN")
	refused("an endless position", position, structure, "seat", "Infinity")
	refused("a position outside the sheet", position, structure, "seat", "1e300")
	refused("a position just outside the sheet", position, structure, "seat", "-100000.5")
	refused("an unknown block", position, structure, "door", "1")
	for _, kind := range domain.AllSheetBlockKinds() {
		pgExec(t, ctx, pool, position, structure, string(kind), "100000")
	}

	crewQuery := `INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, $2, 'Shop', $3) RETURNING id`
	refused("a crew on a missing version", crewQuery, structure, 2, "observe")
	refused("a crew in an unknown mode", crewQuery, structure, 1, "warn")
	var crew int64
	for _, mode := range domain.AllCrewModes() {
		crew = seed.id(crewQuery, structure, 1, string(mode))
	}

	action := seed.id(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth) VALUES ('session_spawn', $1, 'human', 'alice', 1) RETURNING id`, seed.session(seed.claude, "", nil))
	hold := `INSERT INTO seat_holds (crew_id, seat_key, lineage_id, action_id, started_at, ended_at, end_reason) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	refused("a place of nobody", hold, crew, "desk", nil, nil, seed.now, nil, nil)
	refused("an end without a reason", hold, crew, "desk", first, nil, seed.now, seed.now, nil)
	refused("a reason without an end", hold, crew, "desk", first, nil, seed.now, nil, "stopped")
	refused("an unknown reason", hold, crew, "desk", first, nil, seed.now, seed.now, "tired")
	for _, end := range domain.AllSeatHoldEnds() {
		pgExec(t, ctx, pool, hold, crew, "desk", first, action, seed.now, seed.now, string(end))
	}
	pgExec(t, ctx, pool, hold, crew, "desk", first, nil, seed.now, nil, nil)
	pgExec(t, ctx, pool, hold, crew, "desk", second, nil, seed.now, nil, nil)
	refused("a second seat for one lineage", hold, crew, "billing", first, nil, seed.now, nil, nil)
	pgExec(t, ctx, pool, hold, crew, "desk", nil, action, seed.now, nil, nil)
	refused("a second place for one launch", hold, crew, "billing", nil, action, seed.now, nil, nil)
}
