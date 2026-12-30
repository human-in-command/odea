package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type stubUIOrgMembersRepo struct {
	uiports.UIOrgAdminRepository
	uiports.UIOrgTeamsAdminRepository
	rights            uiports.UIOrgRights
	teamSummary       uiports.UITeamSummary
	teamSummaryErr    error
	memberRow         uiports.UIOrgMemberRow
	memberErr         error
	userLogin         string
	removeThreadsLeft []int64
	departureThreads  []int64
	departureErr      error
	accountTarget     uiports.UIOrgAccountStateRow
	accountTargetErr  error
	setStateErr       error
	lastAddTeamID     int64
	lastRemoveParams  uiports.RemoveTeamMemberTxParams
	lastDeparture     uiports.OrgDepartureTxParams
	lastAccountState  uiports.SetOrgAccountStateTxParams
	roleChangeErr     error
	lastRoleChange    uiports.ChangeOrgMemberRoleTxParams
}

var (
	_ uiports.UIOrgMembersRepository      = (*stubUIOrgMembersRepo)(nil)
	_ uiports.UIOrgAccountStateRepository = (*stubUIOrgMembersRepo)(nil)
)

func (s *stubUIOrgMembersRepo) GetOrgRights(context.Context, int64, int64) (uiports.UIOrgRights, error) {
	return s.rights, nil
}
func (s *stubUIOrgMembersRepo) GetTeamSummary(context.Context, int64) (uiports.UITeamSummary, error) {
	return s.teamSummary, s.teamSummaryErr
}
func (s *stubUIOrgMembersRepo) GetOrgMemberByLogin(context.Context, int64, string) (uiports.UIOrgMemberRow, error) {
	return s.memberRow, s.memberErr
}
func (s *stubUIOrgMembersRepo) GetUserLoginByID(context.Context, int64) (string, error) {
	return s.userLogin, nil
}
func (s *stubUIOrgMembersRepo) AddTeamMemberTx(_ context.Context, _, teamID, _ int64, _ string, _ time.Time) error {
	s.lastAddTeamID = teamID
	return nil
}
func (s *stubUIOrgMembersRepo) RemoveTeamMemberTx(_ context.Context, p uiports.RemoveTeamMemberTxParams) ([]int64, error) {
	s.lastRemoveParams = p
	return s.removeThreadsLeft, nil
}
func (s *stubUIOrgMembersRepo) OrgDepartureTx(_ context.Context, p uiports.OrgDepartureTxParams) ([]int64, error) {
	s.lastDeparture = p
	return s.departureThreads, s.departureErr
}
func (s *stubUIOrgMembersRepo) GetOrgAccountStateTarget(context.Context, int64, string) (uiports.UIOrgAccountStateRow, error) {
	return s.accountTarget, s.accountTargetErr
}
func (s *stubUIOrgMembersRepo) ChangeOrgMemberRoleTx(_ context.Context, p uiports.ChangeOrgMemberRoleTxParams) error {
	s.lastRoleChange = p
	return s.roleChangeErr
}
func (s *stubUIOrgMembersRepo) SetOrgAccountStateTx(_ context.Context, p uiports.SetOrgAccountStateTxParams) error {
	s.lastAccountState = p
	return s.setStateErr
}

func TestAddAndRemoveTeamMember(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	ctx := context.Background()

	repo := &stubUIOrgMembersRepo{
		rights:            uiports.UIOrgRights{OrgExists: true, Role: "admin"},
		teamSummary:       uiports.UITeamSummary{ID: 10, OrganizationID: 1, Name: "Core"},
		memberRow:         uiports.UIOrgMemberRow{UserID: 42, Login: "alice", Role: "member"},
		removeThreadsLeft: []int64{2, 9},
	}
	svc := NewService(Stores{OrgAdmin: repo, OrgTeamsAdmin: repo, OrgMembers: repo, OrgAccountState: repo}, clk, "test")

	repo.teamSummaryErr = domain.ErrNotFound
	_, err := svc.AddTeamMember(ctx, 1, 10, "alice")
	assertInvitationRefusal(t, err, 404, apiv3.CodeUnknownOrganization)

	repo.teamSummaryErr = nil
	repo.rights = uiports.UIOrgRights{OrgExists: true, Role: "member"}
	_, err = svc.AddTeamMember(ctx, 1, 10, "alice")
	assertInvitationRefusal(t, err, 403, apiv3.CodeNotOrganizationAdmin)

	repo.rights = uiports.UIOrgRights{OrgExists: true, Role: "admin"}
	repo.memberErr = domain.ErrNotFound
	_, err = svc.AddTeamMember(ctx, 1, 10, "alice")
	assertInvitationRefusal(t, err, 404, apiv3.CodeNotMember)

	repo.memberErr = nil
	login, err := svc.AddTeamMember(ctx, 1, 10, " Alice ")
	if err != nil || login != "alice" || repo.lastAddTeamID != 10 {
		t.Fatalf("unexpected AddTeamMember result: login=%q team=%d err=%v", login, repo.lastAddTeamID, err)
	}

	res, err := svc.RemoveTeamMember(ctx, 1, 10, "alice")
	if err != nil || res.Login != "alice" || len(res.ThreadsLeft) != 2 {
		t.Fatalf("unexpected RemoveTeamMember result: %+v err=%v", res, err)
	}
}

func TestLeaveAndRemoveOrgMember(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	ctx := context.Background()

	repo := &stubUIOrgMembersRepo{
		rights:           uiports.UIOrgRights{OrgExists: true, Role: "owner"},
		userLogin:        "owner1",
		departureThreads: []int64{4},
		departureErr:     domain.DecideOwnerLoss(domain.OrgRoleOwner, 0),
	}
	svc := NewService(Stores{OrgAdmin: repo, OrgTeamsAdmin: repo, OrgMembers: repo, OrgAccountState: repo}, clk, "test")

	_, err := svc.LeaveOrganization(ctx, 1, 10)
	assertInvitationRefusal(t, err, 409, apiv3.CodeLastOwner)

	repo.departureErr = nil
	res, err := svc.LeaveOrganization(ctx, 1, 10)
	if err != nil || res.Login != "owner1" || len(res.ThreadsLeft) != 1 {
		t.Fatalf("unexpected LeaveOrganization result: %+v err=%v", res, err)
	}

	repo.rights = uiports.UIOrgRights{OrgExists: true, Role: "admin"}
	repo.memberRow = uiports.UIOrgMemberRow{UserID: 42, Login: "owner2", Role: "owner"}
	_, err = svc.RemoveOrgMember(ctx, 1, 10, "owner2")
	assertInvitationRefusal(t, err, 403, apiv3.CodeRoleTooHigh)

	repo.memberRow = uiports.UIOrgMemberRow{UserID: 42, Login: "bob", Role: "member"}
	res, err = svc.RemoveOrgMember(ctx, 1, 10, "bob")
	if err != nil || res.Login != "bob" || repo.lastDeparture.TargetUserID != 42 {
		t.Fatalf("unexpected RemoveOrgMember result: %+v err=%v", res, err)
	}
}

func TestSetOrgAccountState(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	ctx := context.Background()

	ownerRole := "owner"
	adminRole := "admin"
	repo := &stubUIOrgMembersRepo{
		rights: uiports.UIOrgRights{OrgExists: true, Role: "admin"},
	}
	svc := NewService(Stores{OrgAdmin: repo, OrgTeamsAdmin: repo, OrgMembers: repo, OrgAccountState: repo}, clk, "test")

	repo.accountTarget = uiports.UIOrgAccountStateRow{UserID: 1, Login: "self", Role: &adminRole}
	_, err := svc.SetOrgAccountState(ctx, 1, 10, "self", "suspended")
	assertInvitationRefusal(t, err, 409, apiv3.CodeSelf)

	repo.accountTarget = uiports.UIOrgAccountStateRow{UserID: 2, Login: "root", PlatformAdmin: true, Role: &adminRole}
	_, err = svc.SetOrgAccountState(ctx, 1, 10, "root", "suspended")
	assertInvitationRefusal(t, err, 403, apiv3.CodePlatformAdmin)

	repo.accountTarget = uiports.UIOrgAccountStateRow{UserID: 2, Login: "boss", Role: &ownerRole}
	_, err = svc.SetOrgAccountState(ctx, 1, 10, "boss", "suspended")
	assertInvitationRefusal(t, err, 403, apiv3.CodeRoleTooHigh)

	repo.rights = uiports.UIOrgRights{OrgExists: true, Role: "owner"}
	repo.accountTarget = uiports.UIOrgAccountStateRow{UserID: 2, Login: "multi", Role: &adminRole, OtherOrgsCount: 1}
	_, err = svc.SetOrgAccountState(ctx, 1, 10, "multi", "suspended")
	assertInvitationRefusal(t, err, 409, apiv3.CodeOtherOrganization)

	repo.accountTarget = uiports.UIOrgAccountStateRow{UserID: 2, Login: "onlyadmin", Role: &adminRole}
	repo.setStateErr = uiports.ErrLastActiveOrgAdmin
	_, err = svc.SetOrgAccountState(ctx, 1, 10, "onlyadmin", "suspended")
	assertInvitationRefusal(t, err, 409, apiv3.CodeLastAdmin)

	repo.setStateErr = nil
	login, err := svc.SetOrgAccountState(ctx, 1, 10, "onlyadmin", "active")
	if err != nil || login != "onlyadmin" || repo.lastAccountState.TargetState != "active" {
		t.Fatalf("unexpected SetOrgAccountState result: login=%q state=%q err=%v", login, repo.lastAccountState.TargetState, err)
	}
}

func TestChangeOrgMemberRole(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	ctx := context.Background()

	repo := &stubUIOrgMembersRepo{
		rights:    uiports.UIOrgRights{OrgExists: true, Role: "admin"},
		memberRow: uiports.UIOrgMemberRow{UserID: 42, Login: "bob", Role: "member"},
	}
	svc := NewService(Stores{OrgAdmin: repo, OrgTeamsAdmin: repo, OrgMembers: repo, OrgAccountState: repo}, clk, "test")

	_, err := svc.ChangeOrgMemberRole(ctx, 1, 10, "bob", "superuser")
	assertInvitationRefusal(t, err, 422, apiv3.CodeInvalidField)

	repo.rights = uiports.UIOrgRights{OrgExists: true, Role: ""}
	_, err = svc.ChangeOrgMemberRole(ctx, 1, 10, "bob", "guest")
	assertInvitationRefusal(t, err, 404, apiv3.CodeUnknownOrganization)

	repo.rights = uiports.UIOrgRights{OrgExists: true, Role: "admin"}
	repo.memberErr = domain.ErrNotFound
	_, err = svc.ChangeOrgMemberRole(ctx, 1, 10, "bob", "guest")
	assertInvitationRefusal(t, err, 404, apiv3.CodeNotMember)

	repo.memberErr = nil
	repo.roleChangeErr = domain.DecideOrgRoleReach(domain.OrgRoleAdmin, domain.OrgRoleOwner)
	_, err = svc.ChangeOrgMemberRole(ctx, 1, 10, "bob", "owner")
	assertInvitationRefusal(t, err, 403, apiv3.CodeRoleTooHigh)

	repo.roleChangeErr = nil
	res, err := svc.ChangeOrgMemberRole(ctx, 1, 10, " Bob ", "guest")
	if err != nil || res.Login != "bob" || res.Role != domain.OrgRoleGuest {
		t.Fatalf("unexpected ChangeOrgMemberRole result: %+v err=%v", res, err)
	}
	if repo.lastRoleChange.TargetUserID != 42 || repo.lastRoleChange.Role != domain.OrgRoleGuest || repo.lastRoleChange.ActorUserID != 1 {
		t.Fatalf("unexpected role change params: %+v", repo.lastRoleChange)
	}
}

func TestPlatformAdminManagesMembersOfAnOrganizationTheyDoNotBelongTo(t *testing.T) {
	ctx := context.Background()
	repo := &stubUIOrgMembersRepo{
		rights:      uiports.UIOrgRights{OrgExists: true, PlatformAdmin: true},
		teamSummary: uiports.UITeamSummary{ID: 10, OrganizationID: 1, Name: "Core"},
		memberRow:   uiports.UIOrgMemberRow{UserID: 42, Login: "boss", Role: "owner"},
	}
	clk := ports.NewFakeClock(time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC))
	svc := NewService(Stores{OrgAdmin: repo, OrgTeamsAdmin: repo, OrgMembers: repo, OrgAccountState: repo}, clk, "test")

	if _, err := svc.AddTeamMember(ctx, 1, 10, "boss"); err != nil {
		t.Fatalf("AddTeamMember: %v", err)
	}
	if _, err := svc.RemoveTeamMember(ctx, 1, 10, "boss"); err != nil {
		t.Fatalf("RemoveTeamMember: %v", err)
	}
	if _, err := svc.ChangeOrgMemberRole(ctx, 1, 1, "boss", "admin"); err != nil || !repo.lastRoleChange.ActorPlatformAdmin {
		t.Fatalf("ChangeOrgMemberRole = %v, params %+v", err, repo.lastRoleChange)
	}
	if _, err := svc.RemoveOrgMember(ctx, 1, 1, "boss"); err != nil || repo.lastDeparture.TargetUserID != 42 {
		t.Fatalf("RemoveOrgMember = %v, params %+v", err, repo.lastDeparture)
	}
	_, err := svc.LeaveOrganization(ctx, 1, 1)
	assertInvitationRefusal(t, err, 404, apiv3.CodeUnknownOrganization)
}
