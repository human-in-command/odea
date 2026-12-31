package auth

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
)

// setupTeamStub records the name of the team created during the first-organization setup.
type setupTeamStub struct {
	authports.UserProvisioning
	teamName string
	audited  []string
}

func (p *setupTeamStub) CreateUser(_ context.Context, u domain.User) (domain.User, error) {
	u.ID = 1
	return u, nil
}

func (p *setupTeamStub) CreateOrganization(_ context.Context, name string) (domain.Organization, error) {
	return domain.Organization{ID: 1, Name: name}, nil
}

func (p *setupTeamStub) CreateMembership(_ context.Context, _, _ int64, _ string) error { return nil }

func (p *setupTeamStub) CreateTeam(_ context.Context, orgID int64, name string, isDefault bool) (domain.Team, error) {
	p.teamName = name
	return domain.Team{ID: 2, OrganizationID: orgID, Name: name, IsDefault: isDefault}, nil
}

func (p *setupTeamStub) AddTeamMember(_ context.Context, _, _ int64) error { return nil }

func (p *setupTeamStub) RecordAdminEntries(_ context.Context, entries []domain.AuditLogEntry) error {
	for _, entry := range entries {
		p.audited = append(p.audited, entry.Action)
	}
	return nil
}

type setupUsersStub struct {
	authports.Users
}

func (setupUsersStub) CountUsers(_ context.Context) (int64, error) { return 0, nil }

type setupSessionsStub struct {
	authports.Sessions
}

func (setupSessionsStub) UpsertCodeAuthFactor(_ context.Context, _ int64, _ []byte) error { return nil }
func (setupSessionsStub) CreateUISession(_ context.Context, _ domain.UISession) error     { return nil }
func (setupSessionsStub) RecordUILogin(_ context.Context, _ *int64, _ bool, _, _, _, _ string) error {
	return nil
}

type setupTxStub struct{}

func (setupTxStub) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (setupTxStub) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

type setupClockStub struct{}

func (setupClockStub) Now() time.Time { return time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC) }

// The first organization's default team is stored as "General".
func TestSetupStoresFirstOrganizationDefaultTeamAsGeneral(t *testing.T) {
	prov := &setupTeamStub{}
	svc := NewService(setupTxStub{}, Stores{
		Users:        setupUsersStub{},
		Provisioning: prov,
		Sessions:     setupSessionsStub{},
	}, setupClockStub{})

	res, err := svc.Setup(context.Background(), SetupInput{
		Login:            "owner",
		Email:            "owner@example.com",
		PersonalCode:     "correct-horse-battery",
		OrganizationName: "Acme",
	})
	if err != nil {
		t.Fatalf("Setup error: %v", err)
	}
	want := []string{"user.create", "user.administrator.grant", "organization.create"}
	if !slices.Equal(prov.audited, want) {
		t.Fatalf("setup journal = %v, want %v", prov.audited, want)
	}
	if prov.teamName != "General" || res.Team.Name != "General" {
		t.Fatalf("default team name = %q (result %q), want \"General\"", prov.teamName, res.Team.Name)
	}
	if prov.teamName != domain.DefaultTeamName {
		t.Fatalf("default team name %q differs from domain.DefaultTeamName %q", prov.teamName, domain.DefaultTeamName)
	}
}
