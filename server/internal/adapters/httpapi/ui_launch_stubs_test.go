package httpapi

import (
	"context"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UILaunchRepository = (*fakeUIRepo)(nil)
	_ uiports.UILaunchRepository = (*stubUIRepo)(nil)
)

func (s *stubUIRepo) ListLaunchInventoryChoices(context.Context, int64) ([]uiports.LaunchInventoryChoice, error) {
	return nil, nil
}

func (s *stubUIRepo) ListSuspendedProviders(context.Context, int64) (map[string]bool, error) {
	return nil, nil
}

func (s *stubUIRepo) ListLaunchInstallations(context.Context, int64) ([]uiports.LaunchInstallationRow, error) {
	return nil, nil
}
func (s *stubUIRepo) ListLaunchMachines(context.Context, int64) ([]uiports.LaunchMachineRow, error) {
	return nil, nil
}
func (s *stubUIRepo) UserHasAnyThread(context.Context, int64) (bool, error) {
	return false, nil
}
