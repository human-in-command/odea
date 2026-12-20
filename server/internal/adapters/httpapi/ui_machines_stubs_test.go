package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var (
	_ ports.UIMachinesRepository = (*fakeUIRepo)(nil)
	_ ports.UIMachinesRepository = (*stubUIRepo)(nil)
)

func (f *fakeUIRepo) LookupMachineForInstallCode(context.Context, int64, string) (ports.UIInstallMachineLookup, error) {
	return ports.UIInstallMachineLookup{}, domain.ErrNotFound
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
func (f *fakeUIRepo) EnsureReconnectTable(context.Context) error { return nil }
func (f *fakeUIRepo) ListUIReconnects(context.Context, int64) ([]ports.UIReconnectRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOwnedHandoffIDs(context.Context, []int64, int64) (map[int64]bool, error) {
	return nil, nil
}
func (f *fakeUIRepo) GetUIHandoffNote(context.Context, int64, int64) (ports.UIHandoffNoteRow, error) {
	return ports.UIHandoffNoteRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) UpdateUISessionRole(context.Context, int64, int64, string) (string, error) {
	return "", domain.ErrNotFound
}
func (f *fakeUIRepo) EnsureHumanAgent(context.Context, int64, string) (int64, string, error) {
	return 0, "", nil
}

func (s *stubUIRepo) LookupMachineForInstallCode(context.Context, int64, string) (ports.UIInstallMachineLookup, error) {
	return ports.UIInstallMachineLookup{}, domain.ErrNotFound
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
func (s *stubUIRepo) EnsureReconnectTable(context.Context) error { return nil }
func (s *stubUIRepo) ListUIReconnects(context.Context, int64) ([]ports.UIReconnectRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListOwnedHandoffIDs(context.Context, []int64, int64) (map[int64]bool, error) {
	return nil, nil
}
func (s *stubUIRepo) GetUIHandoffNote(context.Context, int64, int64) (ports.UIHandoffNoteRow, error) {
	return ports.UIHandoffNoteRow{}, domain.ErrNotFound
}
func (s *stubUIRepo) UpdateUISessionRole(context.Context, int64, int64, string) (string, error) {
	return "", domain.ErrNotFound
}
func (s *stubUIRepo) EnsureHumanAgent(context.Context, int64, string) (int64, string, error) {
	return 0, "", nil
}
