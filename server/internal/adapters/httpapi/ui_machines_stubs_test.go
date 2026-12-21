package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIMachinesRepository = (*fakeUIRepo)(nil)
	_ uiports.UIMachinesRepository = (*stubUIRepo)(nil)
)

func (f *fakeUIRepo) LookupMachineForInstallCode(context.Context, int64, string) (uiports.UIInstallMachineLookup, error) {
	return uiports.UIInstallMachineLookup{}, domain.ErrNotFound
}
func (f *fakeUIRepo) CreateInstallationCode(context.Context, int64, string, *int64, time.Time, string, time.Time) error {
	return nil
}
func (f *fakeUIRepo) ListActiveOwnedMachineIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (f *fakeUIRepo) SetToolAccountLaunchWeight(context.Context, int64, int64, domain.LaunchWeight, time.Time) (string, error) {
	return "", domain.ErrNotFound
}
func (f *fakeUIRepo) ListUIReconnects(context.Context, int64) ([]uiports.UIReconnectRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOwnedHandoffIDs(context.Context, []int64, int64) (map[int64]bool, error) {
	return nil, nil
}
func (f *fakeUIRepo) GetUIHandoffNote(context.Context, int64, int64) (uiports.UIHandoffNoteRow, error) {
	return uiports.UIHandoffNoteRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) UpdateUISessionRole(context.Context, int64, int64, string) (string, error) {
	return "", domain.ErrNotFound
}
func (f *fakeUIRepo) EnsureHumanAgent(context.Context, int64, string) (int64, string, error) {
	return 0, "", nil
}

func (s *stubUIRepo) LookupMachineForInstallCode(context.Context, int64, string) (uiports.UIInstallMachineLookup, error) {
	return uiports.UIInstallMachineLookup{}, domain.ErrNotFound
}
func (s *stubUIRepo) CreateInstallationCode(context.Context, int64, string, *int64, time.Time, string, time.Time) error {
	return nil
}
func (s *stubUIRepo) ListActiveOwnedMachineIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubUIRepo) SetToolAccountLaunchWeight(context.Context, int64, int64, domain.LaunchWeight, time.Time) (string, error) {
	return "", domain.ErrNotFound
}
func (s *stubUIRepo) ListUIReconnects(context.Context, int64) ([]uiports.UIReconnectRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOwnedHandoffIDs(context.Context, []int64, int64) (map[int64]bool, error) {
	return nil, nil
}
func (s *stubUIRepo) GetUIHandoffNote(context.Context, int64, int64) (uiports.UIHandoffNoteRow, error) {
	return uiports.UIHandoffNoteRow{}, domain.ErrNotFound
}
func (s *stubUIRepo) UpdateUISessionRole(context.Context, int64, int64, string) (string, error) {
	return "", domain.ErrNotFound
}
func (s *stubUIRepo) EnsureHumanAgent(context.Context, int64, string) (int64, string, error) {
	return 0, "", nil
}
