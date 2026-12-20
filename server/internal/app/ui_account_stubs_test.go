package app

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var (
	_ ports.UIAccountRepository = (*stubToolAccountUIRepo)(nil)
	_ ports.UIAccountRepository = (*stubMachineActionsUIRepo)(nil)
	_ ports.UIAccountRepository = (*stubUIOperationsRepo)(nil)
	_ ports.UIPeopleRepository  = (*stubToolAccountUIRepo)(nil)
	_ ports.UIPeopleRepository  = (*stubMachineActionsUIRepo)(nil)
	_ ports.UIPeopleRepository  = (*stubUIOperationsRepo)(nil)
)

func (s *stubToolAccountUIRepo) GetUIDocument(context.Context, int64, int64) (ports.UIDocumentDetailRow, error) {
	return ports.UIDocumentDetailRow{}, domain.ErrNotFound
}
func (s *stubToolAccountUIRepo) ListAuthFactors(context.Context, int64) ([]ports.UIAuthFactorRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListAdminEnrollments(context.Context, string, int, time.Time) ([]domain.Enrollment, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListUILogins(context.Context, bool, int64, int) ([]ports.UILoginRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) MarkUILoginSeen(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}
func (s *stubToolAccountUIRepo) ListUIMachineChoices(context.Context, int64) ([]ports.UIMachineChoiceRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListMyPeopleOrgs(context.Context, int64) ([]ports.UIPeopleOrgSummary, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListOrgMembers(context.Context, int64) ([]ports.UIPeopleMemberRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListOrgTeams(context.Context, int64) ([]ports.UIPeopleTeamRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListOrgTeamMembers(context.Context, int64) ([]ports.UIPeopleTeamMemberRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListOrgInvitations(context.Context, int64) ([]ports.UIPeopleInvitationRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListOrgFormerMembers(context.Context, int64) ([]ports.UIPeopleFormerRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListAllOrgsSummary(context.Context) ([]ports.UIPeopleOtherOrgRow, error) {
	return nil, nil
}

func (s *stubMachineActionsUIRepo) GetUIDocument(context.Context, int64, int64) (ports.UIDocumentDetailRow, error) {
	return ports.UIDocumentDetailRow{}, domain.ErrNotFound
}
func (s *stubMachineActionsUIRepo) ListAuthFactors(context.Context, int64) ([]ports.UIAuthFactorRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListAdminEnrollments(context.Context, string, int, time.Time) ([]domain.Enrollment, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListUILogins(context.Context, bool, int64, int) ([]ports.UILoginRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) MarkUILoginSeen(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}
func (s *stubMachineActionsUIRepo) ListUIMachineChoices(context.Context, int64) ([]ports.UIMachineChoiceRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListMyPeopleOrgs(context.Context, int64) ([]ports.UIPeopleOrgSummary, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListOrgMembers(context.Context, int64) ([]ports.UIPeopleMemberRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListOrgTeams(context.Context, int64) ([]ports.UIPeopleTeamRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListOrgTeamMembers(context.Context, int64) ([]ports.UIPeopleTeamMemberRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListOrgInvitations(context.Context, int64) ([]ports.UIPeopleInvitationRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListOrgFormerMembers(context.Context, int64) ([]ports.UIPeopleFormerRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListAllOrgsSummary(context.Context) ([]ports.UIPeopleOtherOrgRow, error) {
	return nil, nil
}

func (s *stubUIOperationsRepo) GetUIDocument(context.Context, int64, int64) (ports.UIDocumentDetailRow, error) {
	return ports.UIDocumentDetailRow{}, domain.ErrNotFound
}
func (s *stubUIOperationsRepo) ListAuthFactors(context.Context, int64) ([]ports.UIAuthFactorRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListAdminEnrollments(context.Context, string, int, time.Time) ([]domain.Enrollment, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListUILogins(context.Context, bool, int64, int) ([]ports.UILoginRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) MarkUILoginSeen(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}
func (s *stubUIOperationsRepo) ListUIMachineChoices(context.Context, int64) ([]ports.UIMachineChoiceRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListMyPeopleOrgs(context.Context, int64) ([]ports.UIPeopleOrgSummary, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListOrgMembers(context.Context, int64) ([]ports.UIPeopleMemberRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListOrgTeams(context.Context, int64) ([]ports.UIPeopleTeamRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListOrgTeamMembers(context.Context, int64) ([]ports.UIPeopleTeamMemberRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListOrgInvitations(context.Context, int64) ([]ports.UIPeopleInvitationRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListOrgFormerMembers(context.Context, int64) ([]ports.UIPeopleFormerRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListAllOrgsSummary(context.Context) ([]ports.UIPeopleOtherOrgRow, error) {
	return nil, nil
}
