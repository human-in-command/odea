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

func TestStructureChangesMigration000166(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000166_")); err != nil {
		t.Fatalf("migrate pre-000166: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'observe') RETURNING id`, structure)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000166: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000166_structure_changes.sql")
	if err != nil {
		t.Fatalf("read 000166: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if kept := seed.id(`SELECT count(*) FROM crews WHERE id = $1 AND removed_at IS NULL`, crew); kept != 1 {
		t.Error("the migration removed a crew")
	}

	refused := func(name, query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	change := `INSERT INTO structure_changes (structure_id, version_number, gesture) VALUES ($1, $2, $3) RETURNING id`
	refused("a change to a missing version", change, structure, 2, "validate")
	refused("an unknown gesture", change, structure, 1, "paint")
	var changeID int64
	for _, gesture := range domain.AllCrewChangeGestures() {
		changeID = seed.id(change, structure, 1, string(gesture))
	}
	touched := `INSERT INTO structure_change_crews (change_id, crew_id, former_structure_id, former_version_number, former_mode, mode) VALUES ($1, $2, $3, $4, $5, $6)`
	refused("half of a former state", touched, changeID, crew, structure, nil, nil, "block")
	refused("an unknown mode", touched, changeID, crew, nil, nil, nil, "warn")
	pgExec(t, ctx, pool, touched, changeID, crew, structure, 1, "observe", "block")
	refused("the same crew twice", touched, changeID, crew, nil, nil, nil, "block")
}
