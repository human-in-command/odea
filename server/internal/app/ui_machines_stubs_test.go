package app

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

var (
	_ ports.UIMachinesRepository = (*stubToolAccountUIRepo)(nil)
	_ ports.UIMachinesRepository = (*stubMachineActionsUIRepo)(nil)
	_ ports.UIMachinesRepository = (*stubUIOperationsRepo)(nil)
)

func (s *stubToolAccountUIRepo) LookupMachineForInstallCode(context.Context, int64, string) (ports.UIInstallMachineLookup, error) {
	return ports.UIInstallMachineLookup{}, domain.ErrNotFound
}
func (s *stubToolAccountUIRepo) CreateInstallationCode(context.Context, int64, string, *int64, time.Time, string, time.Time) error {
	return nil
}
func (s *stubToolAccountUIRepo) ListActiveOwnedMachineIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) SetToolAccountLaunchWeight(context.Context, int64, int64, domain.LaunchWeight, time.Time) (string, error) {
	return "", domain.ErrNotFound
}
func (s *stubToolAccountUIRepo) EnsureReconnectTable(context.Context) error { return nil }
func (s *stubToolAccountUIRepo) ListUIReconnects(context.Context, int64) ([]ports.UIReconnectRow, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) ListOwnedHandoffIDs(context.Context, []int64, int64) (map[int64]bool, error) {
	return nil, nil
}
func (s *stubToolAccountUIRepo) GetUIHandoffNote(context.Context, int64, int64) (ports.UIHandoffNoteRow, error) {
	return ports.UIHandoffNoteRow{}, domain.ErrNotFound
}
func (s *stubToolAccountUIRepo) UpdateUISessionRole(context.Context, int64, int64, string) (string, error) {
	return "", domain.ErrNotFound
}
func (s *stubToolAccountUIRepo) EnsureHumanAgent(context.Context, int64, string) (int64, string, error) {
	return 0, "", nil
}

func (s *stubMachineActionsUIRepo) LookupMachineForInstallCode(context.Context, int64, string) (ports.UIInstallMachineLookup, error) {
	return ports.UIInstallMachineLookup{}, domain.ErrNotFound
}
func (s *stubMachineActionsUIRepo) CreateInstallationCode(context.Context, int64, string, *int64, time.Time, string, time.Time) error {
	return nil
}
func (s *stubMachineActionsUIRepo) ListActiveOwnedMachineIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) SetToolAccountLaunchWeight(context.Context, int64, int64, domain.LaunchWeight, time.Time) (string, error) {
	return "", domain.ErrNotFound
}
func (s *stubMachineActionsUIRepo) EnsureReconnectTable(context.Context) error { return nil }
func (s *stubMachineActionsUIRepo) ListUIReconnects(context.Context, int64) ([]ports.UIReconnectRow, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) ListOwnedHandoffIDs(context.Context, []int64, int64) (map[int64]bool, error) {
	return nil, nil
}
func (s *stubMachineActionsUIRepo) GetUIHandoffNote(context.Context, int64, int64) (ports.UIHandoffNoteRow, error) {
	return ports.UIHandoffNoteRow{}, domain.ErrNotFound
}
func (s *stubMachineActionsUIRepo) UpdateUISessionRole(context.Context, int64, int64, string) (string, error) {
	return "", domain.ErrNotFound
}
func (s *stubMachineActionsUIRepo) EnsureHumanAgent(context.Context, int64, string) (int64, string, error) {
	return 0, "", nil
}

func (s *stubUIOperationsRepo) LookupMachineForInstallCode(context.Context, int64, string) (ports.UIInstallMachineLookup, error) {
	return ports.UIInstallMachineLookup{}, domain.ErrNotFound
}
func (s *stubUIOperationsRepo) CreateInstallationCode(context.Context, int64, string, *int64, time.Time, string, time.Time) error {
	return nil
}
func (s *stubUIOperationsRepo) ListActiveOwnedMachineIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) SetToolAccountLaunchWeight(context.Context, int64, int64, domain.LaunchWeight, time.Time) (string, error) {
	return "", domain.ErrNotFound
}
func (s *stubUIOperationsRepo) EnsureReconnectTable(context.Context) error { return nil }
func (s *stubUIOperationsRepo) ListUIReconnects(context.Context, int64) ([]ports.UIReconnectRow, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) ListOwnedHandoffIDs(context.Context, []int64, int64) (map[int64]bool, error) {
	return nil, nil
}
func (s *stubUIOperationsRepo) GetUIHandoffNote(context.Context, int64, int64) (ports.UIHandoffNoteRow, error) {
	return ports.UIHandoffNoteRow{}, domain.ErrNotFound
}
func (s *stubUIOperationsRepo) UpdateUISessionRole(context.Context, int64, int64, string) (string, error) {
	return "", domain.ErrNotFound
}
func (s *stubUIOperationsRepo) EnsureHumanAgent(context.Context, int64, string) (int64, string, error) {
	return 0, "", nil
}
