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

func TestCrewAgreementsMigration000174(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000174_")); err != nil {
		t.Fatalf("migrate pre-000174: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	asker := seed.session(seed.claude, "", nil)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'block') RETURNING id`, structure)
	thread := seed.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, seed.claude, seed.user)
	invitation := seed.id(`INSERT INTO pending_invitations (thread_id, agent_id, invited_by, invited_by_kind, invited_by_label, include_history, reads_from, expires_at)
		VALUES ($1, $2, $3, 'agent', 'web-claude@laptop', TRUE, 0, now()) RETURNING id`, thread, seed.gemini, seed.claude)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000174: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000174_crew_agreements.sql")
	if err != nil {
		t.Fatalf("read 000174: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if kept := seed.id(`SELECT count(*) FROM pending_invitations WHERE id = $1 AND agreement_id IS NULL AND held_at IS NULL`, invitation); kept != 1 {
		t.Error("the migration changed an invitation")
	}

	accepted := func(gesture domain.StructureGestureKind, state domain.CrewAgreementState, reason *string, session, person *int64) bool {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO crew_agreements
			(crew_id, structure_id, version_number, gesture, asker_session_id, request, why, state, answer_reason, answered_by_session, answered_by_user, created_at)
			VALUES ($1, $2, 1, $3, $4, 'kept', 'not foreseen', $5, $6, $7, $8, now())`,
			crew, structure, string(gesture), asker, string(state), reason, session, person)
		return err == nil
	}
	closing, why := domain.StructureGestureCloseThread, "Still in use."
	for _, state := range []domain.CrewAgreementState{domain.CrewAgreementPending, domain.CrewAgreementAccepted, domain.CrewAgreementMade, domain.CrewAgreementNotMade} {
		if !accepted(closing, state, nil, nil, nil) {
			t.Errorf("state %q is refused", state)
		}
	}
	if !accepted(closing, domain.CrewAgreementRefused, &why, &asker, nil) {
		t.Error("a refusal with its reason is refused")
	}
	if accepted(closing, domain.CrewAgreementRefused, nil, &asker, nil) {
		t.Error("a session refuses without a reason")
	}
	if accepted(closing, domain.CrewAgreementAccepted, nil, &asker, &seed.user) {
		t.Error("two people answer one agreement")
	}
	if accepted("paint", domain.CrewAgreementPending, nil, nil, nil) || accepted(closing, "lost", nil, nil, nil) {
		t.Error("an unknown gesture or state is accepted")
	}
	agreement := seed.id(`SELECT min(id) FROM crew_agreements`)
	pgExec(t, ctx, pool, `UPDATE pending_invitations SET agreement_id = $2 WHERE id = $1`, invitation, agreement)
	pgExec(t, ctx, pool, `DELETE FROM crew_agreements WHERE id = $1`, agreement)
	if kept := seed.id(`SELECT count(*) FROM pending_invitations WHERE id = $1 AND agreement_id IS NULL`, invitation); kept != 1 {
		t.Error("an invitation does not outlive its agreement")
	}
}
