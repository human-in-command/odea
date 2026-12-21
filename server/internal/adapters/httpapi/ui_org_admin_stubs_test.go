package httpapi

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIOrgAdminRepository = (*fakeUIRepo)(nil)
	_ uiports.UIOrgAdminRepository = (*stubUIRepo)(nil)
)

func (s *stubUIRepo) GetOrgRights(context.Context, int64, int64) (uiports.UIOrgRights, error) {
	return uiports.UIOrgRights{}, nil
}

func (s *stubUIRepo) IsUserPlatformAdmin(context.Context, int64) (bool, error) {
	return false, nil
}

func (s *stubUIRepo) CreateOrganizationTx(context.Context, uiports.CreateOrganizationTxParams) (uiports.CreateOrganizationTxResult, error) {
	return uiports.CreateOrganizationTxResult{}, nil
}

func (s *stubUIRepo) RenameOrganizationTx(context.Context, uiports.RenameOrganizationTxParams) error {
	return nil
}

func (s *stubUIRepo) TeamBelongsToOrg(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (s *stubUIRepo) CreateInvitationTx(context.Context, uiports.CreateInvitationTxParams) (int64, error) {
	return 0, nil
}

func (s *stubUIRepo) RevokeInvitationTx(context.Context, int64, int64, int64, time.Time, func(uiports.RevokeInvitationRow) error) error {
	return nil
}

func (s *stubUIRepo) CreateTeamTx(context.Context, uiports.CreateTeamTxParams) (int64, error) {
	return 0, nil
}

func (s *stubUIRepo) GetTeamSummary(context.Context, int64) (uiports.UITeamSummary, error) {
	return uiports.UITeamSummary{}, nil
}

func (s *stubUIRepo) DeleteTeamTx(context.Context, int64, int64, int64, string, time.Time) (uiports.DeleteTeamTxResult, error) {
	return uiports.DeleteTeamTxResult{}, nil
}
