package postgres_test

import (
	"context"
	"errors"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestStructureArchiveMigration000170(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000170_")); err != nil {
		t.Fatalf("migrate pre-000170: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	change := `INSERT INTO structure_changes (structure_id, version_number, gesture) VALUES ($1, 1, $2) RETURNING id`
	seed.id(change, structure, "validate")

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000170: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000170_structure_archive.sql")
	if err != nil {
		t.Fatalf("read 000170: %v", err)
	}
	pgExec(t, ctx, pool, string(body))

	if kept := seed.id(`SELECT count(*) FROM structures WHERE id = $1 AND archived_at IS NULL`, structure); kept != 1 {
		t.Error("the migration archived a structure")
	}
	seed.id(change, structure, "archive")
	pgExec(t, ctx, pool, `INSERT INTO structure_changes (structure_id, version_number, gesture, state) VALUES ($1, 1, 'archive', 'pending')`, structure)
	seed.id(change, structure, "restore")
	if _, err := pool.Exec(ctx, change, structure, "paint"); err == nil {
		t.Error("an unknown gesture is accepted")
	}
}

func TestAStructureIsArchivedAndRestoredPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service, owner := bench.service(), domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	structure := bench.create(supportPlan("Greet"), nil)

	if err := bench.structures.SetStructureArchived(ctx, bench.stranger, structure, &bench.now); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("archive as another user: %v, want not found", err)
	}
	if _, err := service.Archive(ctx, owner, structure, "Unused"); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if listed, err := service.List(ctx, owner, true); err != nil || len(listed) != 1 || listed[0].ArchivedAt == nil {
		t.Errorf("listed = %+v, %v", listed, err)
	}
	shown, err := service.Restore(ctx, owner, structure, "")
	if err != nil || shown.Record.ArchivedAt != nil || shown.Version.Number != 1 {
		t.Fatalf("restored = %+v, %v", shown.Record, err)
	}
	changes, err := service.Changes(ctx, owner, structure)
	if err != nil || len(changes) != 2 || changes[0].Gesture != domain.CrewChangeRestore || changes[1].Reason != "Unused" {
		t.Errorf("history = %+v, %v", changes, err)
	}
}
