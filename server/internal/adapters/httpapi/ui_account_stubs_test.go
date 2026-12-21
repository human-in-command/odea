package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIAccountRepository = (*fakeUIRepo)(nil)
	_ uiports.UIAccountRepository = (*stubUIRepo)(nil)
	_ uiports.UIPeopleRepository  = (*fakeUIRepo)(nil)
	_ uiports.UIPeopleRepository  = (*stubUIRepo)(nil)
)

func (f *fakeUIRepo) GetUIDocument(context.Context, int64, int64) (uiports.UIDocumentDetailRow, error) {
	return uiports.UIDocumentDetailRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) ListAuthFactors(context.Context, int64) ([]uiports.UIAuthFactorRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListAdminEnrollments(context.Context, string, int, time.Time) ([]domain.Enrollment, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListUILogins(context.Context, bool, int64, int) ([]uiports.UILoginRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) MarkUILoginSeen(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) ListUIMachineChoices(context.Context, int64) ([]uiports.UIMachineChoiceRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListMyPeopleOrgs(context.Context, int64) ([]uiports.UIPeopleOrgSummary, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOrgMembers(context.Context, int64) ([]uiports.UIPeopleMemberRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOrgTeams(context.Context, int64) ([]uiports.UIPeopleTeamRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOrgTeamMembers(context.Context, int64) ([]uiports.UIPeopleTeamMemberRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOrgInvitations(context.Context, int64) ([]uiports.UIPeopleInvitationRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOrgFormerMembers(context.Context, int64) ([]uiports.UIPeopleFormerRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListAllOrgsSummary(context.Context) ([]uiports.UIPeopleOtherOrgRow, error) {
	return nil, nil
}

func (s *stubUIRepo) GetUIDocument(context.Context, int64, int64) (uiports.UIDocumentDetailRow, error) {
	return uiports.UIDocumentDetailRow{}, domain.ErrNotFound
}
func (s *stubUIRepo) ListAuthFactors(context.Context, int64) ([]uiports.UIAuthFactorRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListAdminEnrollments(context.Context, string, int, time.Time) ([]domain.Enrollment, error) {
	return nil, nil
}
func (s *stubUIRepo) ListUILogins(context.Context, bool, int64, int) ([]uiports.UILoginRow, error) {
	return nil, nil
}
func (s *stubUIRepo) MarkUILoginSeen(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}
func (s *stubUIRepo) ListUIMachineChoices(context.Context, int64) ([]uiports.UIMachineChoiceRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListMyPeopleOrgs(context.Context, int64) ([]uiports.UIPeopleOrgSummary, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOrgMembers(context.Context, int64) ([]uiports.UIPeopleMemberRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOrgTeams(context.Context, int64) ([]uiports.UIPeopleTeamRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOrgTeamMembers(context.Context, int64) ([]uiports.UIPeopleTeamMemberRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOrgInvitations(context.Context, int64) ([]uiports.UIPeopleInvitationRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOrgFormerMembers(context.Context, int64) ([]uiports.UIPeopleFormerRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListAllOrgsSummary(context.Context) ([]uiports.UIPeopleOtherOrgRow, error) {
	return nil, nil
}
