package postgres_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

func TestPlatformAdminOrganizationActionsAreAudited(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := testpg.NewDatabase(t)
	repo := postgres.NewUIRepo(pool)
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)

	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed insert: %v\n%s", err, query)
		}
		return id
	}
	admin := insert(`INSERT INTO users (login, display_name, platform_admin, kind, state) VALUES ('root', 'Root', TRUE, 'administration', 'active') RETURNING id`)
	gone := insert(`INSERT INTO users (login, display_name, email, state) VALUES ('gone', 'Gone', 'gone@example.test', 'suspended') RETURNING id`)
	heir := insert(`INSERT INTO users (login, display_name, email, state) VALUES ('heir', 'Heir', 'heir@example.test', 'active') RETURNING id`)
	orgID := insert(`INSERT INTO organizations (name, created_at) VALUES ('Orphaned', $1) RETURNING id`, now)
	for userID, role := range map[int64]domain.OrgRole{gone: domain.OrgRoleOwner, heir: domain.OrgRoleMember} {
		if _, err := pool.Exec(ctx, `INSERT INTO memberships (organization_id, user_id, role, created_at) VALUES ($1, $2, $3, $4)`,
			orgID, userID, string(role), now); err != nil {
			t.Fatalf("seed membership: %v", err)
		}
	}
	setRole := func(userID int64, login string, role domain.OrgRole) error {
		return repo.ChangeOrgMemberRoleTx(ctx, uiports.ChangeOrgMemberRoleTxParams{
			ActorUserID: admin, ActorPlatformAdmin: true, OrgID: orgID, TargetUserID: userID, TargetLogin: login, Role: role, Now: now,
		})
	}
	depart := func(userID int64, login string, role domain.OrgRole) error {
		_, err := repo.OrgDepartureTx(ctx, uiports.OrgDepartureTxParams{
			ActorUserID: admin, OrgID: orgID, TargetUserID: userID, TargetLogin: login, TargetRole: string(role), Now: now,
		})
		return err
	}
	assertLastOwner := func(err error) {
		t.Helper()
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeLastOwner {
			t.Fatalf("refusal = %v, want %s", err, apiv3.CodeLastOwner)
		}
	}

	assertLastOwner(setRole(gone, "gone", domain.OrgRoleMember))
	assertLastOwner(depart(gone, "gone", domain.OrgRoleOwner))

	if err := setRole(heir, "heir", domain.OrgRoleOwner); err != nil {
		t.Fatalf("appoint a new owner: %v", err)
	}
	assertLastOwner(setRole(heir, "heir", domain.OrgRoleAdmin))
	assertLastOwner(depart(heir, "heir", domain.OrgRoleOwner))

	teamID, err := repo.CreateTeamTx(ctx, uiports.CreateTeamTxParams{ActorUserID: admin, OrgID: orgID, Name: "Core", Now: now})
	if err != nil {
		t.Fatalf("create team: %v", err)
	}
	var adminTeams int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM team_members WHERE user_id = $1`, admin).Scan(&adminTeams); err != nil || adminTeams != 0 {
		t.Fatalf("administration account joined %d team(s), %v; want none", adminTeams, err)
	}
	if err := repo.AddTeamMemberTx(ctx, admin, teamID, heir, "heir", now); err != nil {
		t.Fatalf("add team member: %v", err)
	}
	if _, err := repo.RemoveTeamMemberTx(ctx, uiports.RemoveTeamMemberTxParams{ActorUserID: admin, TeamID: teamID, TargetUserID: heir, TargetLogin: "heir", Now: now}); err != nil {
		t.Fatalf("remove team member: %v", err)
	}
	invID, err := repo.CreateInvitationTx(ctx, uiports.CreateInvitationTxParams{
		ActorUserID: admin, OrgID: orgID, Role: "owner", CodeHash: strings.Repeat("e", 64), Now: now, ExpiresAt: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	if err := repo.RevokeInvitationTx(ctx, orgID, invID, admin, now, func(uiports.RevokeInvitationRow) error { return nil }); err != nil {
		t.Fatalf("revoke invitation: %v", err)
	}
	if _, err := repo.DeleteTeamTx(ctx, teamID, orgID, admin, "Core", now); err != nil {
		t.Fatalf("delete team: %v", err)
	}
	if err := depart(gone, "gone", domain.OrgRoleOwner); err != nil {
		t.Fatalf("remove the former owner: %v", err)
	}

	var actions []string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(array_agg(action ORDER BY id), '{}') FROM audit_log WHERE actor_user_id = $1`, admin).Scan(&actions); err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	want := []string{"membership.role", "team.create", "team.member.add", "team.member.remove", "invitation.create", "invitation.revoke", "team.delete", "membership.remove"}
	if !slices.Equal(actions, want) {
		t.Fatalf("audited actions = %v, want %v", actions, want)
	}
}
