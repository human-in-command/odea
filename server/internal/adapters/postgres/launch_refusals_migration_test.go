package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestLaunchRefusalsMigration000189(t *testing.T) {
	pool := testpg.NewDatabaseBeforeMigration(t, "000189_")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	seed := newLineageSeed(t, ctx, pool)
	sessID := seed.session(seed.claude, "", nil)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000189: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000189_launch_refusals.sql")
	if err != nil {
		t.Fatalf("read 000189: %v", err)
	}
	pgExec(t, ctx, pool, string(body))

	if _, err := pool.Exec(ctx, `
		INSERT INTO launch_refusals (owner_user_id, kind, machine_id, reason)
		VALUES ($1, 'invalid_kind', $2, 'bad')
	`, seed.user, seed.machine); err == nil {
		t.Fatal("invalid kind was accepted")
	}

	repo := postgres.NewOrchestrationRepo(pool)
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	for _, kind := range domain.AllLaunchRefusalKinds() {
		sid := sessID
		rec, recErr := repo.RecordLaunchRefusal(ctx, domain.LaunchRefusal{
			OwnerUserID: seed.user,
			Kind:        kind,
			MachineID:   seed.machine,
			SessionID:   &sid,
			Repo:        "demo-repo",
			ReasonCode:  "repository_needs_approval",
			Reason:      "Project not approved on host.",
			TriedTools:  []string{"claude-code", "codex"},
			OccurredAt:  now,
		})
		if recErr != nil {
			t.Fatalf("RecordLaunchRefusal(%s): %v", kind, recErr)
		}
		// Second unseen record for the same (owner, kind, session) updates in place.
		dup, dupErr := repo.RecordLaunchRefusal(ctx, domain.LaunchRefusal{
			OwnerUserID: seed.user,
			Kind:        kind,
			MachineID:   seed.machine,
			SessionID:   &sid,
			Repo:        "demo-repo",
			ReasonCode:  "repository_needs_approval",
			Reason:      "Still not approved.",
			TriedTools:  []string{"claude-code", "codex", "gemini"},
			OccurredAt:  now.Add(time.Minute),
		})
		if dupErr != nil {
			t.Fatalf("RecordLaunchRefusal dedup(%s): %v", kind, dupErr)
		}
		if dup.ID != rec.ID {
			t.Fatalf("dedup created new row %d, want existing %d", dup.ID, rec.ID)
		}
		seen, seenErr := repo.MarkLaunchRefusalSeen(ctx, seed.user, rec.ID, now.Add(2*time.Minute))
		if seenErr != nil {
			t.Fatalf("MarkLaunchRefusalSeen(%s): %v", kind, seenErr)
		}
		if seen.SeenAt == nil || seen.Reason != "Still not approved." {
			t.Fatalf("unexpected seen record: %+v", seen)
		}
	}
}
