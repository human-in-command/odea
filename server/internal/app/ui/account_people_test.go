package ui

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIAccountPeopleRepo struct {
	docErr       error
	seenFound    bool
	allLoginsArg bool
	orgs         []uiports.UIPeopleOrgSummary
	members      map[int64][]uiports.UIPeopleMemberRow
	teams        map[int64][]uiports.UIPeopleTeamRow
	teamTags     map[int64][]string
	teamMembers  map[int64][]uiports.UIPeopleTeamMemberRow
	invitations  map[int64][]uiports.UIPeopleInvitationRow
	former       map[int64][]uiports.UIPeopleFormerRow
	allOrgs      []uiports.UIPeopleOtherOrgRow
}

func (s *stubUIAccountPeopleRepo) GetUIDocument(context.Context, int64, int64) (uiports.UIDocumentDetailRow, error) {
	if s.docErr != nil {
		return uiports.UIDocumentDetailRow{}, s.docErr
	}
	return uiports.UIDocumentDetailRow{ID: 5, Title: "Doc"}, nil
}
func (s *stubUIAccountPeopleRepo) ListAuthFactors(context.Context, int64) ([]uiports.UIAuthFactorRow, error) {
	return []uiports.UIAuthFactorRow{{ID: 1, Kind: "code"}}, nil
}
func (s *stubUIAccountPeopleRepo) ListAdminEnrollments(_ context.Context, ownerID int64, _ string, _ int, _ time.Time) ([]domain.Enrollment, error) {
	return []domain.Enrollment{{ID: 2, UserCode: "abc", OwnerUserID: &ownerID}}, nil
}
func (s *stubUIAccountPeopleRepo) ListUILogins(_ context.Context, all bool, _ int64, _ int) ([]uiports.UILoginRow, error) {
	s.allLoginsArg = all
	return []uiports.UILoginRow{{ID: 3, OK: true}}, nil
}
func (s *stubUIAccountPeopleRepo) MarkUILoginSeen(context.Context, int64, int64, time.Time) (bool, error) {
	return s.seenFound, nil
}
func (s *stubUIAccountPeopleRepo) ListUIMachineChoices(context.Context, int64) ([]uiports.UIMachineChoiceRow, error) {
	return []uiports.UIMachineChoiceRow{{ID: 4, Key: "claude", Kind: domain.ChoiceKindTool, State: domain.ChoiceStateConfirmed}}, nil
}
func (s *stubUIAccountPeopleRepo) ListMyPeopleOrgs(context.Context, int64) ([]uiports.UIPeopleOrgSummary, error) {
	return s.orgs, nil
}
func (s *stubUIAccountPeopleRepo) ListOrgMembers(_ context.Context, orgID int64) ([]uiports.UIPeopleMemberRow, error) {
	return s.members[orgID], nil
}
func (s *stubUIAccountPeopleRepo) ListOrgTeams(_ context.Context, orgID int64) ([]uiports.UIPeopleTeamRow, error) {
	return s.teams[orgID], nil
}
func (s *stubUIAccountPeopleRepo) TeamContextTagsByIDs(context.Context, []int64) (map[int64][]string, error) {
	return s.teamTags, nil
}
func (s *stubUIAccountPeopleRepo) ListOrgTeamMembers(_ context.Context, orgID int64) ([]uiports.UIPeopleTeamMemberRow, error) {
	return s.teamMembers[orgID], nil
}
func (s *stubUIAccountPeopleRepo) ListOrgInvitations(_ context.Context, orgID int64) ([]uiports.UIPeopleInvitationRow, error) {
	return s.invitations[orgID], nil
}
func (s *stubUIAccountPeopleRepo) ListOrgFormerMembers(_ context.Context, orgID int64) ([]uiports.UIPeopleFormerRow, error) {
	return s.former[orgID], nil
}
func (s *stubUIAccountPeopleRepo) ListAllOrgsSummary(context.Context) ([]uiports.UIPeopleOtherOrgRow, error) {
	return s.allOrgs, nil
}

func TestUIAccountAndPeople(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	ext := "external"
	repo := &stubUIAccountPeopleRepo{
		docErr: domain.ErrNotFound,
		orgs:   []uiports.UIPeopleOrgSummary{{ID: 10, Name: "Acme", State: "active", Role: "owner"}},
		members: map[int64][]uiports.UIPeopleMemberRow{
			10: {{UserID: 1, Login: "alice", Role: "owner", JoinedAt: now}},
		},
		teams: map[int64][]uiports.UIPeopleTeamRow{
			10: {{ID: 20, Name: "Core", IsDefault: true, CreatedAt: now}},
		},
		teamTags: map[int64][]string{20: {"work"}},
		teamMembers: map[int64][]uiports.UIPeopleTeamMemberRow{
			10: {{TeamID: 20, Login: "alice"}},
		},
		invitations: map[int64][]uiports.UIPeopleInvitationRow{
			10: {
				{ID: 30, CreatedBy: "alice", UsedBy: &ext, CreatedAt: now, ExpiresAt: now.Add(time.Hour)},
			},
		},
		former: map[int64][]uiports.UIPeopleFormerRow{
			10: {{Login: "bob", State: "suspended", Elsewhere: 1}},
		},
		allOrgs: []uiports.UIPeopleOtherOrgRow{
			{ID: 10, Name: "Acme"},
			{ID: 11, Name: "Beta", MemberCount: 2, TeamCount: 1},
		},
	}
	svc := NewService(Stores{Account: repo, People: repo, PeopleAdmin: repo, TeamContexts: repo}, ports.NewFakeClock(now), "test")
	admin := domain.Actor{Kind: domain.ActorOperator, UserID: 1, PlatformAdmin: true}
	member := domain.Actor{Kind: domain.ActorOperator, UserID: 2}

	if _, err := svc.GetUIDocument(context.Background(), admin, 5); err == nil {
		t.Fatal("expected not found for missing doc")
	} else {
		var r *domain.Refusal
		if !errors.As(err, &r) || r.HTTPStatus() != http.StatusNotFound {
			t.Fatalf("unexpected refusal: %v", err)
		}
	}

	for _, actor := range []domain.Actor{member, admin} {
		enrs, err := svc.ListAdminEnrollments(context.Background(), actor, "pending", 50)
		if err != nil || len(enrs) != 1 || *enrs[0].OwnerUserID != actor.UserID {
			t.Fatalf("ListAdminEnrollments(%d): %v %+v", actor.UserID, err, enrs)
		}
	}

	if err := svc.MarkUILoginSeen(context.Background(), admin, 3); err == nil {
		t.Fatal("expected not found when login missing")
	}
	repo.seenFound = true
	if err := svc.MarkUILoginSeen(context.Background(), admin, 3); err != nil {
		t.Fatalf("MarkUILoginSeen: %v", err)
	}

	if _, err := svc.ListUILogins(context.Background(), admin, false, 10); err != nil || !repo.allLoginsArg {
		t.Fatalf("expected admin ListUILogins all=true, err=%v", err)
	}
	if _, err := svc.ListUILogins(context.Background(), admin, true, 10); err != nil || repo.allLoginsArg {
		t.Fatalf("expected admin ListUILogins own only all=false, err=%v", err)
	}

	orgs, err := svc.ListPeopleOrganizations(context.Background(), admin)
	if err != nil {
		t.Fatalf("ListPeopleOrganizations: %v", err)
	}
	if len(orgs) != 2 {
		t.Fatalf("expected 2 org entries, got %d", len(orgs))
	}
	if !orgs[0].Members[0].IsMe || len(orgs[0].Suspended) != 1 || !orgs[0].Suspended[0].Elsewhere {
		t.Fatalf("unexpected own org mapping: %+v", orgs[0])
	}
	if orgs[0].Invitations[0].CreatedBy == nil || orgs[0].Invitations[0].UsedBy != nil || orgs[0].Invitations[0].State != "pending" {
		t.Fatalf("unexpected invitation anonymization/state: %+v", orgs[0].Invitations[0])
	}
	if !orgs[1].IsOwnSummary || orgs[1].ID != 11 {
		t.Fatalf("unexpected admin summary org: %+v", orgs[1])
	}
}
