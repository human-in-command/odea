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

func TestStructureObservationsMigration000168(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000168_")); err != nil {
		t.Fatalf("migrate pre-000168: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'observe') RETURNING id`, structure)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000168: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000168_structure_observations.sql")
	if err != nil {
		t.Fatalf("read 000168: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if kept := seed.id(`SELECT count(*) FROM crews WHERE id = $1`, crew); kept != 1 {
		t.Error("the migration touched a crew")
	}

	observation := `INSERT INTO structure_observations
		(crew_id, structure_id, version_number, gesture, verdict, reason, seat_constraint, thread_constraint, author_party, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())`
	accepted := func(version int, gesture domain.StructureGestureKind, verdict domain.StructureVerdict, reason domain.StructureAnswerReason, seat, thread *string, party domain.PlanParty) bool {
		t.Helper()
		_, err := pool.Exec(ctx, observation, crew, structure, version, string(gesture), string(verdict), string(reason), seat, thread, string(party))
		return err == nil
	}
	wake, yes, foreseen, bySeat := domain.StructureGestureWake, domain.StructureVerdictYes, domain.StructureReasonForeseen, domain.PlanPartySeat
	for _, gesture := range domain.AllStructureGestureKinds() {
		if !accepted(1, gesture, yes, foreseen, nil, nil, bySeat) {
			t.Errorf("gesture %q is refused", gesture)
		}
	}
	for _, verdict := range domain.AllStructureVerdicts() {
		if !accepted(1, wake, verdict, foreseen, nil, nil, bySeat) {
			t.Errorf("verdict %q is refused", verdict)
		}
	}
	for _, reason := range domain.AllStructureAnswerReasons() {
		if accepted(1, wake, yes, reason, nil, nil, bySeat) == (reason == domain.StructureReasonNotConcerned) {
			t.Errorf("reason %q: only a gesture that does not concern the crew is left out", reason)
		}
	}
	for _, party := range domain.AllPlanParties() {
		if !accepted(1, wake, yes, foreseen, nil, nil, party) {
			t.Errorf("party %q is refused", party)
		}
	}
	levels, goal := "levels", "goal"
	if accepted(1, wake, yes, foreseen, &levels, &goal, bySeat) {
		t.Error("an answer stands on two constraints")
	}
	if accepted(2, wake, yes, foreseen, nil, nil, bySeat) {
		t.Error("an observation follows a missing version")
	}
	if accepted(1, "paint", yes, foreseen, nil, nil, bySeat) {
		t.Error("an unknown gesture is accepted")
	}
}
