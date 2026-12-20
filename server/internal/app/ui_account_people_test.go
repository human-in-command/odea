package app

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type stubUIAccountPeopleRepo struct {
	ports.UIRepository
	docErr       error
	seenFound    bool
	allLoginsArg bool
	orgs         []ports.UIPeopleOrgSummary
	members      map[int64][]ports.UIPeopleMemberRow
	teams        map[int64][]ports.UIPeopleTeamRow
	teamTags     map[int64][]string
	teamMembers  map[int64][]ports.UIPeopleTeamMemberRow
	invitations  map[int64][]ports.UIPeopleInvitationRow
	former       map[int64][]ports.UIPeopleFormerRow
	allOrgs      []ports.UIPeopleOtherOrgRow
}

func (s *stubUIAccountPeopleRepo) GetUIDocument(context.Context, int64, int64) (ports.UIDocumentDetailRow, error) {
	if s.docErr != nil {
		return ports.UIDocumentDetailRow{}, s.docErr
	}
	return ports.UIDocumentDetailRow{ID: 5, Title: "Doc"}, nil
}
func (s *stubUIAccountPeopleRepo) ListAuthFactors(context.Context, int64) ([]ports.UIAuthFactorRow, error) {
	return []ports.UIAuthFactorRow{{ID: 1, Kind: "code"}}, nil
}
func (s *stubUIAccountPeopleRepo) ListAdminEnrollments(context.Context, string, int, time.Time) ([]domain.Enrollment, error) {
	return []domain.Enrollment{{ID: 2, UserCode: "abc"}}, nil
}
func (s *stubUIAccountPeopleRepo) ListUILogins(_ context.Context, all bool, _ int64, _ int) ([]ports.UILoginRow, error) {
	s.allLoginsArg = all
	return []ports.UILoginRow{{ID: 3, OK: true}}, nil
}
func (s *stubUIAccountPeopleRepo) MarkUILoginSeen(context.Context, int64, int64, time.Time) (bool, error) {
	return s.seenFound, nil
}
func (s *stubUIAccountPeopleRepo) ListUIMachineChoices(context.Context, int64) ([]ports.UIMachineChoiceRow, error) {
	return []ports.UIMachineChoiceRow{{ID: 4, Key: "claude", Kind: domain.ChoiceKindTool, State: domain.ChoiceStateConfirmed}}, nil
}
func (s *stubUIAccountPeopleRepo) ListMyPeopleOrgs(context.Context, int64) ([]ports.UIPeopleOrgSummary, error) {
	return s.orgs, nil
}
func (s *stubUIAccountPeopleRepo) ListOrgMembers(_ context.Context, orgID int64) ([]ports.UIPeopleMemberRow, error) {
	return s.members[orgID], nil
}
func (s *stubUIAccountPeopleRepo) ListOrgTeams(_ context.Context, orgID int64) ([]ports.UIPeopleTeamRow, error) {
	return s.teams[orgID], nil
}
func (s *stubUIAccountPeopleRepo) TeamContextTagsByIDs(context.Context, []int64) (map[int64][]string, error) {
	return s.teamTags, nil
}
func (s *stubUIAccountPeopleRepo) ListOrgTeamMembers(_ context.Context, orgID int64) ([]ports.UIPeopleTeamMemberRow, error) {
	return s.teamMembers[orgID], nil
}
func (s *stubUIAccountPeopleRepo) ListOrgInvitations(_ context.Context, orgID int64) ([]ports.UIPeopleInvitationRow, error) {
	return s.invitations[orgID], nil
}
func (s *stubUIAccountPeopleRepo) ListOrgFormerMembers(_ context.Context, orgID int64) ([]ports.UIPeopleFormerRow, error) {
	return s.former[orgID], nil
}
func (s *stubUIAccountPeopleRepo) ListAllOrgsSummary(context.Context) ([]ports.UIPeopleOtherOrgRow, error) {
	return s.allOrgs, nil
}

func TestUIAccountAndPeople(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	ext := "external"
	repo := &stubUIAccountPeopleRepo{
		docErr: domain.ErrNotFound,
		orgs:   []ports.UIPeopleOrgSummary{{ID: 10, Name: "Acme", State: "active", Role: "owner"}},
		members: map[int64][]ports.UIPeopleMemberRow{
			10: {{UserID: 1, Login: "alice", Role: "owner", JoinedAt: now}},
		},
		teams: map[int64][]ports.UIPeopleTeamRow{
			10: {{ID: 20, Name: "Core", IsDefault: true, CreatedAt: now}},
		},
		teamTags: map[int64][]string{20: {"work"}},
		teamMembers: map[int64][]ports.UIPeopleTeamMemberRow{
			10: {{TeamID: 20, Login: "alice"}},
		},
		invitations: map[int64][]ports.UIPeopleInvitationRow{
			10: {
				{ID: 30, CreatedBy: "alice", UsedBy: &ext, CreatedAt: now, ExpiresAt: now.Add(time.Hour)},
			},
		},
		former: map[int64][]ports.UIPeopleFormerRow{
			10: {{Login: "bob", State: "suspended", Elsewhere: 1}},
		},
		allOrgs: []ports.UIPeopleOtherOrgRow{
			{ID: 10, Name: "Acme"},
			{ID: 11, Name: "Beta", MemberCount: 2, TeamCount: 1},
		},
	}
	svc := NewUIService(repo, ports.NewFakeClock(now), "test")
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

	if _, err := svc.ListAdminEnrollments(context.Background(), member, "pending", 50); err == nil {
		t.Fatal("expected forbidden for non-admin enrollments")
	}
	if enrs, err := svc.ListAdminEnrollments(context.Background(), admin, "pending", 50); err != nil || len(enrs) != 1 {
		t.Fatalf("ListAdminEnrollments: %v %+v", err, enrs)
	}

	if err := svc.MarkUILoginSeen(context.Background(), admin, 3); err == nil {
		t.Fatal("expected not found when login missing")
	}
	repo.seenFound = true
	if err := svc.MarkUILoginSeen(context.Background(), admin, 3); err != nil {
		t.Fatalf("MarkUILoginSeen: %v", err)
	}

	if _, err := svc.ListUILogins(context.Background(), admin, 10); err != nil || !repo.allLoginsArg {
		t.Fatalf("expected admin ListUILogins all=true, err=%v", err)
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
