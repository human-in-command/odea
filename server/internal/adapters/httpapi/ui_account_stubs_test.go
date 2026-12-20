package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var (
	_ ports.UIAccountRepository = (*fakeUIRepo)(nil)
	_ ports.UIAccountRepository = (*stubUIRepo)(nil)
	_ ports.UIPeopleRepository  = (*fakeUIRepo)(nil)
	_ ports.UIPeopleRepository  = (*stubUIRepo)(nil)
)

func (f *fakeUIRepo) GetUIDocument(context.Context, int64, int64) (ports.UIDocumentDetailRow, error) {
	return ports.UIDocumentDetailRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) ListAuthFactors(context.Context, int64) ([]ports.UIAuthFactorRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListAdminEnrollments(context.Context, string, int, time.Time) ([]domain.Enrollment, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListUILogins(context.Context, bool, int64, int) ([]ports.UILoginRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) MarkUILoginSeen(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) ListUIMachineChoices(context.Context, int64) ([]ports.UIMachineChoiceRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListMyPeopleOrgs(context.Context, int64) ([]ports.UIPeopleOrgSummary, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOrgMembers(context.Context, int64) ([]ports.UIPeopleMemberRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOrgTeams(context.Context, int64) ([]ports.UIPeopleTeamRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOrgTeamMembers(context.Context, int64) ([]ports.UIPeopleTeamMemberRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOrgInvitations(context.Context, int64) ([]ports.UIPeopleInvitationRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOrgFormerMembers(context.Context, int64) ([]ports.UIPeopleFormerRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListAllOrgsSummary(context.Context) ([]ports.UIPeopleOtherOrgRow, error) {
	return nil, nil
}

func (s *stubUIRepo) GetUIDocument(context.Context, int64, int64) (ports.UIDocumentDetailRow, error) {
	return ports.UIDocumentDetailRow{}, domain.ErrNotFound
}
func (s *stubUIRepo) ListAuthFactors(context.Context, int64) ([]ports.UIAuthFactorRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListAdminEnrollments(_ context.Context, stateFilter string, _ int, now time.Time) ([]domain.Enrollment, error) {
	out := make([]domain.Enrollment, 0, len(s.forYou.PendingEnrollments))
	for _, e := range s.forYou.PendingEnrollments {
		if e.ExpiresAt.After(now) && (stateFilter == "all" || e.State == stateFilter) {
			out = append(out, e)
		}
	}
	return out, nil
}
func (s *stubUIRepo) ListUILogins(context.Context, bool, int64, int) ([]ports.UILoginRow, error) {
	return nil, nil
}
func (s *stubUIRepo) MarkUILoginSeen(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}
func (s *stubUIRepo) ListUIMachineChoices(context.Context, int64) ([]ports.UIMachineChoiceRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListMyPeopleOrgs(context.Context, int64) ([]ports.UIPeopleOrgSummary, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOrgMembers(context.Context, int64) ([]ports.UIPeopleMemberRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOrgTeams(context.Context, int64) ([]ports.UIPeopleTeamRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOrgTeamMembers(context.Context, int64) ([]ports.UIPeopleTeamMemberRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOrgInvitations(context.Context, int64) ([]ports.UIPeopleInvitationRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOrgFormerMembers(context.Context, int64) ([]ports.UIPeopleFormerRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListAllOrgsSummary(context.Context) ([]ports.UIPeopleOtherOrgRow, error) {
	return nil, nil
}
