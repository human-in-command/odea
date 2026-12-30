package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

// TestInstallationAvailableVersionMigration000139 upgrades a populated database,
// then checks one open update per installation and who may claim it.
func TestInstallationAvailableVersionMigration000139(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000139_")); err != nil {
		t.Fatalf("migrate pre-000139: %v", err)
	}
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v", err)
		}
		return id
	}
	owner := insert(`INSERT INTO users (login, display_name, email)
		VALUES ('update-owner', 'Update Owner', 'update-owner@example.test') RETURNING id`)
	machineID := insert(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'host-a', 'machine') RETURNING id`, owner)
	capable := insert(`INSERT INTO installations (machine_id, tool, capabilities)
		VALUES ($1, 'tool-a', '{"present":{"odea/host.tool.update":{}}}'::jsonb) RETURNING id`, machineID)
	incapable := insert(`INSERT INTO installations (machine_id, tool) VALUES ($1, 'tool-b') RETURNING id`, machineID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000139: %v", err)
	}
	orchestration := postgres.NewOrchestrationRepo(pool)
	if _, err := orchestration.UpsertInstallation(ctx, domain.Installation{
		MachineID: machineID, Tool: "tool-a", Capabilities: []byte(`{"present":{"odea/host.tool.update":{}}}`),
	}); err != nil {
		t.Fatalf("declare: %v", err)
	}
	repo := postgres.NewMachineRepo(pool)
	target, err := repo.GetToolUpdateTarget(ctx, machineID, owner, "tool-a")
	if err != nil || target.InstallationID != capable || target.AvailableVersion != "" {
		t.Fatalf("target = %+v, %v", target, err)
	}
	if _, err := repo.GetToolUpdateTarget(ctx, machineID, owner+1, "tool-a"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another owner: %v", err)
	}
	now := time.Now().UTC()
	actionID, err := repo.CreateToolUpdateAction(ctx, capable, "update-owner", []byte(`{}`), now)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := repo.CreateToolUpdateAction(ctx, capable, "update-owner", []byte(`{}`), now); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second create: %v, want conflict", err)
	}
	if found, state, err := repo.FindOpenToolUpdate(ctx, capable); err != nil || found != actionID || state != domain.ActionStateRequested {
		t.Fatalf("open = %d %q %v", found, state, err)
	}
	if _, err := repo.CreateToolUpdateAction(ctx, incapable, "update-owner", []byte(`{}`), now); err != nil {
		t.Fatalf("create on the other installation: %v", err)
	}
	claimed, err := orchestration.ClaimPendingActionsForMachine(ctx, machineID, 10)
	if err != nil || len(claimed) != 1 || claimed[0].ID != actionID {
		t.Fatalf("claimed = %+v, %v, want only action %d", claimed, err, actionID)
	}
}
