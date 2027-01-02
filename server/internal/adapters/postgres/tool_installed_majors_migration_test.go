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

func TestToolInstalledMajorsMigration000188(t *testing.T) {
	pool := testpg.NewDatabaseBeforeMigration(t, "000188_")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	var ownerID, machineID, agentID int64
	if err := pool.QueryRow(ctx, `
		WITH owner AS (
			INSERT INTO users (login, display_name, email, platform_admin, created_at)
			VALUES ('alice_lot4', 'Alice', 'alice-lot4@example.test', TRUE, now()) RETURNING id
		), machine AS (
			INSERT INTO machines (owner_user_id, name, kind, created_at)
			SELECT id, 'majorbox4', 'machine', now() FROM owner RETURNING id, owner_user_id
		), installation AS (
			INSERT INTO installations (machine_id, tool, version, version_major, compat_status)
			SELECT id, 'opencode', '1.19.6', '1', 'supported' FROM machine RETURNING machine_id
		), agent AS (
			INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
			SELECT m.id, 'opencode', 'odea-opencode', 'odea', now(), now() FROM machine m RETURNING id
		)
		SELECT m.owner_user_id, m.id, a.id FROM machine m, agent a
	`).Scan(&ownerID, &machineID, &agentID); err != nil {
		t.Fatalf("seed populated db: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000188: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000188 idempotent re-run: %v", err)
	}

	orch := postgres.NewOrchestrationRepo(pool)
	mach := postgres.NewMachineRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

	saved, err := orch.UpsertInstallation(ctx, domain.Installation{
		MachineID:  machineID,
		Tool:       "opencode",
		Version:    "1.19.6",
		MeasuredAt: &now,
		InstalledMajors: []domain.InstalledToolMajor{
			{Major: "1", Version: "1.19.6", CompatStatus: domain.CompatStatusSupported, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", IsDefault: true},
			{Major: "2", Version: "2.7.0", CompatStatus: domain.CompatStatusUntestedNewer, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", UntestedMajor: true},
		},
	})
	if err != nil {
		t.Fatalf("upsert side-by-side majors: %v", err)
	}
	if saved.VersionMajor != "1" || saved.Version != "1.19.6" {
		t.Fatalf("default active major should stay 1, got %q (%q)", saved.VersionMajor, saved.Version)
	}

	instID := saved.ID
	sess1, err := sessRepo.CreateSession(ctx, domain.Session{
		AgentID:        agentID,
		Code:           "mj101",
		Adapter:        "opencode",
		WakeMode:       domain.WakeModePush,
		StartedAt:      now,
		LastSeenAt:     now,
		InstallationID: &instID,
	})
	if err != nil {
		t.Fatalf("create session on major 1: %v", err)
	}

	target, err := mach.GetActiveMajorTarget(ctx, machineID, ownerID, "opencode")
	if err != nil || len(target.Installation.InstalledMajors) != 2 {
		t.Fatalf("get active major target: %v %+v", err, target)
	}
	chosen, needsConfirm, ref := domain.CheckSetActiveMajor(target.Installation, target.Machine, "2", true)
	if ref != nil || !needsConfirm || chosen.Major != "2" {
		t.Fatalf("check set active major: chosen=%+v needsConfirm=%v ref=%+v", chosen, needsConfirm, ref)
	}
	if err := mach.SetInstallationActiveMajor(ctx, saved.ID, machineID, "opencode", chosen, "alice", now, needsConfirm); err != nil {
		t.Fatalf("set installation active major: %v", err)
	}

	redeclared, err := orch.UpsertInstallation(ctx, domain.Installation{
		MachineID:  machineID,
		Tool:       "opencode",
		Version:    "1.19.6",
		MeasuredAt: &now,
		InstalledMajors: []domain.InstalledToolMajor{
			{Major: "1", Version: "1.19.6", CompatStatus: domain.CompatStatusSupported, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", IsDefault: true},
			{Major: "2", Version: "2.7.0", CompatStatus: domain.CompatStatusUntestedNewer, TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99", UntestedMajor: true},
		},
	})
	if err != nil || redeclared.VersionMajor != "2" {
		t.Fatalf("redeclaration lost human selection: %v %+v", err, redeclared)
	}

	gotSess, err := sessRepo.GetSessionByID(ctx, sess1.ID)
	if err != nil || gotSess.ToolVersionMajor != "1" {
		t.Fatalf("session 1 major changed: %v %q", err, gotSess.ToolVersionMajor)
	}
	if err := sessRepo.SetSessionToolVersionMajor(ctx, sess1.ID, &instID, "1"); err != nil {
		t.Fatalf("set session tool version major: %v", err)
	}
	overview, err := mach.ListMachineOverviewInstallations(ctx, machineID)
	if err != nil || len(overview) != 1 || len(overview[0].InstalledMajors) != 2 {
		t.Fatalf("overview installations: %v %+v", err, overview)
	}
	if overview[0].InstalledMajors[0].ActiveSessions != 1 || overview[0].InstalledMajors[1].ActiveSessions != 0 {
		t.Fatalf("active session counts: %+v", overview[0].InstalledMajors)
	}
	if overview[0].InstalledMajors[1].MajorConfirmedBy != "alice" {
		t.Fatalf("major 2 confirmation missing: %+v", overview[0].InstalledMajors[1])
	}
}
