package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestToolMajorConfirmationsMigration000158(t *testing.T) {
	pool, _ := testpg.NewEmptyDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000158_")); err != nil {
		t.Fatalf("migrate pre-000158: %v", err)
	}
	var machineID int64
	if err := pool.QueryRow(ctx, `
		WITH owner AS (
			INSERT INTO users (login, display_name, email, platform_admin, created_at)
			VALUES ('alice_majors', 'Alice', 'alice-majors@example.test', TRUE, now()) RETURNING id
		), machine AS (
			INSERT INTO machines (owner_user_id, name, kind, created_at)
			SELECT id, 'majorbox', 'machine', now() FROM owner RETURNING id
		), installation AS (
			INSERT INTO installations (machine_id, tool, version)
			SELECT id, 'opencode', '1.19.6' FROM machine RETURNING machine_id
		)
		SELECT machine_id FROM installation
	`).Scan(&machineID); err != nil {
		t.Fatalf("seed installation: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000158: %v", err)
	}

	repo := postgres.NewOrchestrationRepo(pool)
	list := func() domain.Installation {
		t.Helper()
		insts, err := repo.ListInstallationsByMachine(ctx, machineID)
		if err != nil || len(insts) != 1 {
			t.Fatalf("list installations: %v %+v", err, insts)
		}
		return insts[0]
	}
	if old := list(); old.UntestedMajor || old.VersionMajor != "" {
		t.Fatalf("an older row waits for a confirmation: %+v", old)
	}
	if _, err := repo.UpsertInstallation(ctx, domain.Installation{
		MachineID: machineID, Tool: "opencode", Version: "2.7.0", CompatStatus: domain.CompatStatusUntestedNewer,
		VersionMajor: "2", UntestedMajor: true,
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if !domain.InstallationAwaitsMajorConfirmation(list()) {
		t.Fatal("the new major does not wait")
	}
	first := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for i, who := range []string{"alice", "bob"} {
		if err := repo.RecordMajorConfirmation(ctx, domain.MajorConfirmation{
			MachineID: machineID, Tool: "opencode", VersionMajor: "2", ConfirmedBy: who,
			ConfirmedAt: first.Add(time.Duration(i) * time.Hour),
		}); err != nil {
			t.Fatalf("confirm: %v", err)
		}
	}
	got := list()
	if domain.InstallationAwaitsMajorConfirmation(got) || got.MajorConfirmedBy != "alice" || !got.MajorConfirmedAt.Equal(first) {
		t.Fatalf("confirmation not kept: %+v", got)
	}
}
