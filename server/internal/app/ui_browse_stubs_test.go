package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

var (
	_ ports.UIBrowseRepository = (*stubToolAccountUIRepo)(nil)
	_ ports.UIBrowseRepository = (*stubMachineActionsUIRepo)(nil)
	_ ports.UIBrowseRepository = (*stubUIOperationsRepo)(nil)
)

func (s *stubToolAccountUIRepo) GetBrowseMachine(context.Context, int64, string) (ports.UIBrowseMachine, error) {
	return ports.UIBrowseMachine{}, nil
}
func (s *stubToolAccountUIRepo) FindBrowseInstallation(context.Context, int64, string) (ports.UIBrowseInstallation, error) {
	return ports.UIBrowseInstallation{}, nil
}
func (s *stubToolAccountUIRepo) CreateBrowseAction(context.Context, int64, string, string, []byte, time.Time) (int64, error) {
	return 0, nil
}
func (s *stubToolAccountUIRepo) GetBrowseActionState(context.Context, int64) (string, []byte, error) {
	return "", nil, nil
}
func (s *stubToolAccountUIRepo) CancelRequestedBrowseAction(context.Context, int64, []byte, time.Time) error {
	return nil
}

func (s *stubMachineActionsUIRepo) GetBrowseMachine(context.Context, int64, string) (ports.UIBrowseMachine, error) {
	return ports.UIBrowseMachine{}, nil
}
func (s *stubMachineActionsUIRepo) FindBrowseInstallation(context.Context, int64, string) (ports.UIBrowseInstallation, error) {
	return ports.UIBrowseInstallation{}, nil
}
func (s *stubMachineActionsUIRepo) CreateBrowseAction(context.Context, int64, string, string, []byte, time.Time) (int64, error) {
	return 0, nil
}
func (s *stubMachineActionsUIRepo) GetBrowseActionState(context.Context, int64) (string, []byte, error) {
	return "", nil, nil
}
func (s *stubMachineActionsUIRepo) CancelRequestedBrowseAction(context.Context, int64, []byte, time.Time) error {
	return nil
}

func (s *stubUIOperationsRepo) GetBrowseMachine(context.Context, int64, string) (ports.UIBrowseMachine, error) {
	return ports.UIBrowseMachine{}, nil
}
func (s *stubUIOperationsRepo) FindBrowseInstallation(context.Context, int64, string) (ports.UIBrowseInstallation, error) {
	return ports.UIBrowseInstallation{}, nil
}
func (s *stubUIOperationsRepo) CreateBrowseAction(context.Context, int64, string, string, []byte, time.Time) (int64, error) {
	return 0, nil
}
func (s *stubUIOperationsRepo) GetBrowseActionState(context.Context, int64) (string, []byte, error) {
	return "", nil, nil
}
func (s *stubUIOperationsRepo) CancelRequestedBrowseAction(context.Context, int64, []byte, time.Time) error {
	return nil
}
