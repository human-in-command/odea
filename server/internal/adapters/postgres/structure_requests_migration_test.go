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

func TestStructureRequestsMigration000167(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000167_")); err != nil {
		t.Fatalf("migrate pre-000167: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	former := seed.id(`INSERT INTO structure_changes (structure_id, version_number, gesture, reason) VALUES ($1, 1, 'install', 'Opening') RETURNING id`, structure)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000167: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000167_structure_requests.sql")
	if err != nil {
		t.Fatalf("read 000167: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if kept := seed.id(`SELECT count(*) FROM structure_changes WHERE id = $1 AND state = 'applied' AND closed_at IS NULL AND reason = 'Opening'`, former); kept != 1 {
		t.Error("a change made before the migration is not applied any more")
	}

	refused := func(name, query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	change := `INSERT INTO structure_changes (structure_id, version_number, gesture, state, closed_at) VALUES ($1, 1, $2, $3, $4) RETURNING id`
	for _, state := range domain.AllStructureChangeStates() {
		closedAt := &seed.now
		if state == domain.StructureChangePending {
			closedAt = nil
		}
		seed.id(change, structure, string(domain.CrewChangeValidate), string(state), closedAt)
	}
	refused("an unknown state", change, structure, "validate", "lost", seed.now)
	refused("a refusal without its date", change, structure, "validate", "refused", nil)
	refused("a closed request that still waits", change, structure, "remove", "pending", seed.now)
	refused("a second request about the versions", change, structure, "edit_draft", "pending", nil)

	install := `INSERT INTO structure_changes (structure_id, version_number, gesture, state, crew_name, crew_mode, crew_repository_id) VALUES ($1, 1, 'install', 'pending', $2, $3, $4) RETURNING id`
	repository := seed.id(`INSERT INTO repositories (owner_user_id, canonical_key, display_name) VALUES ($1, 'example/shop', 'shop') RETURNING id`, seed.user)
	refused("a crew without a mode", install, structure, "Shop", nil, nil)
	refused("a repository without a crew", install, structure, nil, nil, repository)
	refused("an unknown mode", install, structure, "Shop", "warn", nil)
	asked := seed.id(install, structure, "Shop", "observe", repository)
	refused("a second install on the repository", install, structure, "Bakery", "observe", repository)
	seed.id(install, structure, "Bakery", "observe", nil)
	refused("a second install without a repository", install, structure, "Stall", "observe", nil)
	refused("a missing base version", `UPDATE structure_changes SET base_version_number = 9 WHERE id = $1`, asked)

	answer := `INSERT INTO structure_change_answers (change_id, answered_by, answered_at) VALUES ($1, $2, $3)`
	pgExec(t, ctx, pool, answer, asked, seed.user, seed.now)
	refused("a second answer", answer, asked, seed.user, seed.now)
}
