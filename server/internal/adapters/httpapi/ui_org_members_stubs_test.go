package httpapi

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIOrgMembersRepository = (*fakeUIRepo)(nil)
	_ uiports.UIOrgMembersRepository = (*stubUIRepo)(nil)
)

func (s *stubUIRepo) GetOrgMemberByLogin(context.Context, int64, string) (uiports.UIOrgMemberRow, error) {
	return uiports.UIOrgMemberRow{}, nil
}

func (s *stubUIRepo) GetUserLoginByID(context.Context, int64) (string, error) {
	return "", nil
}

func (s *stubUIRepo) AddTeamMemberTx(context.Context, int64, int64, int64, string, time.Time) error {
	return nil
}

func (s *stubUIRepo) RemoveTeamMemberTx(context.Context, uiports.RemoveTeamMemberTxParams) ([]int64, error) {
	return []int64{}, nil
}

func (s *stubUIRepo) OrgDepartureTx(context.Context, uiports.OrgDepartureTxParams) ([]int64, error) {
	return []int64{}, nil
}

func (s *stubUIRepo) GetOrgAccountStateTarget(context.Context, int64, string) (uiports.UIOrgAccountStateRow, error) {
	return uiports.UIOrgAccountStateRow{}, nil
}

func (s *stubUIRepo) SetOrgAccountStateTx(context.Context, uiports.SetOrgAccountStateTxParams) error {
	return nil
}
