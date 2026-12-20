package httpapi

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

var (
	_ ports.AdminRefusalsRepository       = (*fakeAuthRepo)(nil)
	_ ports.AdminMachineDetailsRepository = (*fakeMachineRepo)(nil)
)

func (f *fakeAuthRepo) ListAuthRefusals(context.Context, int, int) ([]ports.AuthRefusalRow, int64, error) {
	return nil, 0, nil
}
func (f *fakeAuthRepo) ListWriteRefusals(context.Context, ports.WriteRefusalFilter, int, int) ([]ports.WriteRefusalRow, int64, error) {
	return nil, 0, nil
}
func (f *fakeAuthRepo) ProbeWrite(context.Context, time.Time) error { return nil }
func (f *fakeMachineRepo) ListActiveMachineTokens(context.Context, []int64) ([]ports.AdminMachineTokenRow, error) {
	return nil, nil
}
func (f *fakeMachineRepo) ListMergedIntoNames(context.Context, []int64) (map[int64]string, error) {
	return nil, nil
}
func (f *fakeMachineRepo) ListMachineAgentIdentities(context.Context, []int64, time.Time) ([]ports.AdminMachineIdentityRow, error) {
	return nil, nil
}
