package httpapi

import (
	"context"
	"time"

	authports "odea/server/internal/ports/auth"
	machinesports "odea/server/internal/ports/machines"
)

var (
	_ authports.AdminRefusals    = (*fakeAuthRepo)(nil)
	_ machinesports.AdminDetails = (*fakeMachineRepo)(nil)
)

func (f *fakeAuthRepo) ListAuthRefusals(context.Context, int, int) ([]authports.AuthRefusalRow, int64, error) {
	return nil, 0, nil
}
func (f *fakeAuthRepo) ListWriteRefusals(context.Context, authports.WriteRefusalFilter, int, int) ([]authports.WriteRefusalRow, int64, error) {
	return nil, 0, nil
}
func (f *fakeAuthRepo) ProbeWrite(context.Context, time.Time) error { return nil }
func (f *fakeMachineRepo) ListActiveMachineTokens(context.Context, []int64) ([]machinesports.AdminMachineTokenRow, error) {
	return nil, nil
}
func (f *fakeMachineRepo) ListMergedIntoNames(context.Context, []int64) (map[int64]string, error) {
	return nil, nil
}
func (f *fakeMachineRepo) ListMachineAgentIdentities(context.Context, []int64, time.Time) ([]machinesports.AdminMachineIdentityRow, error) {
	return nil, nil
}
