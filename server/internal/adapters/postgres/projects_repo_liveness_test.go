package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestMachineLivenessAgreesAcrossProjectsAndLaunchPG17(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	authRepo := postgres.NewAuthRepo(pool)
	machineRepo := postgres.NewMachineRepo(pool)

	user, err := authRepo.CreateUser(ctx, domain.User{
		Login: "liveness_owner", DisplayName: "Liveness Owner",
		Email: "liveness@example.test", State: "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	newMachine := func(name string) domain.Machine {
		t.Helper()
		m, err := machineRepo.CreateMachine(ctx, domain.Machine{
			OwnerUserID: user.ID, Name: name, Kind: "machine", CreatedAt: now,
		})
		if err != nil {
			t.Fatalf("create machine %s: %v", name, err)
		}
		return m
	}
	quiet := newMachine("host-quiet")
	silent := newMachine("host-silent")
	revoked := newMachine("host-revoked")

	insertToken := func(machineID int64, hash string, lastUsed time.Time, revokedAt *time.Time) {
		t.Helper()
		var reason *string
		if revokedAt != nil {
			text := "lost"
			reason = &text
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO machine_tokens (machine_id, token_hash, issued_via, last_used_at, revoked_at, revoked_reason)
			VALUES ($1, $2, 'enrollment', $3, $4, $5)
		`, machineID, hash, lastUsed, revokedAt, reason); err != nil {
			t.Fatalf("insert token %s: %v", hash, err)
		}
	}
	insertInstallation := func(machineID int64, measuredAt time.Time) {
		t.Helper()
		if _, err := pool.Exec(ctx, `
			INSERT INTO installations (machine_id, tool, version, capabilities, measured_at)
			VALUES ($1, 'opencode', '1.0', '{}'::jsonb, $2)
		`, machineID, measuredAt); err != nil {
			t.Fatalf("insert installation: %v", err)
		}
	}
	insertToken(quiet.ID, "tok-quiet", now.Add(-10*time.Second), nil)
	insertInstallation(quiet.ID, now.Add(-8*time.Minute))
	insertToken(silent.ID, "tok-silent", now.Add(-5*time.Minute), nil)
	insertInstallation(silent.ID, now.Add(-5*time.Minute))
	revokedAt := now.Add(-time.Minute)
	insertToken(revoked.ID, "tok-revoked", now.Add(-10*time.Second), &revokedAt)

	projects := postgres.NewProjectsRepo(pool)
	liveness, err := projects.ListOwnerMachineLiveness(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListOwnerMachineLiveness: %v", err)
	}
	launch, err := postgres.NewUIRepo(pool).ListLaunchMachines(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListLaunchMachines: %v", err)
	}
	launchSeen := map[string]*time.Time{}
	for _, row := range launch {
		launchSeen[row.Name] = row.LastActivityAt
	}

	cases := []struct {
		name   string
		id     int64
		online bool
	}{
		{"host-quiet", quiet.ID, true},
		{"host-silent", silent.ID, false},
		{"host-revoked", revoked.ID, false},
	}
	for _, tc := range cases {
		live := liveness[tc.id]
		projectOnline := domain.IsMachineOnline(live, now, domain.MachineConnectorWindow, domain.MachineSessionWindow)
		launchOnline := domain.IsMachineOnline(domain.MachineLiveness{ConnectorSeenAt: launchSeen[tc.name]}, now,
			domain.MachineConnectorWindow, domain.MachineSessionWindow)
		if projectOnline != tc.online {
			t.Errorf("%s: project liveness online = %v, want %v (liveness %+v)", tc.name, projectOnline, tc.online, live)
		}
		if launchOnline != tc.online {
			t.Errorf("%s: launch machine online = %v, want %v (seen %v)", tc.name, launchOnline, tc.online, launchSeen[tc.name])
		}
		if projectOnline != launchOnline {
			t.Errorf("%s: project and launch views disagree (%v vs %v)", tc.name, projectOnline, launchOnline)
		}
	}
	if live := liveness[quiet.ID]; live.ConnectorSeenAt == nil || !live.ConnectorSeenAt.Equal(now.Add(-10*time.Second)) {
		t.Errorf("host-quiet connector seen = %v, want the token use 10 s ago", live.ConnectorSeenAt)
	}
}
