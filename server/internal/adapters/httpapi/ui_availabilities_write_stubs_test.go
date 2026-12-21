package httpapi

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIAvailabilitiesWriteRepository = (*fakeUIRepo)(nil)
	_ uiports.UIAvailabilitiesWriteRepository = (*stubUIRepo)(nil)
)

func (s *stubUIRepo) ResolveOwnedAgentByID(context.Context, int64, int64) (uiports.UIOwnedAgentRow, error) {
	return uiports.UIOwnedAgentRow{}, nil
}
func (s *stubUIRepo) ResolveOwnedAgentByHandle(context.Context, int64, string, string) (uiports.UIOwnedAgentRow, error) {
	return uiports.UIOwnedAgentRow{}, nil
}
func (s *stubUIRepo) ListOpenSessionsForAgent(context.Context, int64) ([]uiports.UIOpenAgentSessionRow, error) {
	return []uiports.UIOpenAgentSessionRow{}, nil
}
func (s *stubUIRepo) IsLiaisonSessionConflicting(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIRepo) HasActiveAvailability(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIRepo) GetAvailabilityForMutation(context.Context, int64, int64) (uiports.UIAvailabilityMutationRow, error) {
	return uiports.UIAvailabilityMutationRow{}, nil
}
func (s *stubUIRepo) GetLiaisonLaunchContext(context.Context, int64, int64, int64) (uiports.UILiaisonLaunchContextRow, error) {
	return uiports.UILiaisonLaunchContextRow{}, nil
}
func (s *stubUIRepo) CreateAvailabilityTx(context.Context, uiports.CreateAvailabilityTxParams) (int64, error) {
	return 0, nil
}
func (s *stubUIRepo) UpdateAvailabilityTx(context.Context, uiports.UpdateAvailabilityTxParams) error {
	return nil
}
func (s *stubUIRepo) RevokeAvailabilityTx(context.Context, uiports.RevokeAvailabilityTxParams) ([]int64, error) {
	return []int64{}, nil
}
func (s *stubUIRepo) GetOpenSessionCode(context.Context, int64) (string, bool, error) {
	return "", false, nil
}
func (s *stubUIRepo) SetMachineLaunchesElsewhereTx(context.Context, int64, int64, bool, time.Time) (bool, error) {
	return false, nil
}
