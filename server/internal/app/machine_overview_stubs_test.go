package app

import (
	"context"

	machinesports "odea/server/internal/ports/machines"
)

var (
	_ machinesports.Overview = (*lot1aMachineRepo)(nil)
	_ machinesports.Overview = (*spawnCatalogTestMachineRepo)(nil)
)

// --- *lot1aMachineRepo ---

func (r *lot1aMachineRepo) ListOverviewMachines(context.Context, bool, int64) ([]machinesports.OverviewMachineRow, error) {
	return nil, nil
}

func (r *lot1aMachineRepo) ListMachineInventoryChoices(context.Context, []int64) ([]machinesports.MachineInventoryChoiceRow, error) {
	return nil, nil
}

func (r *lot1aMachineRepo) ListMachineIgnoredRepos(context.Context, []int64) ([]machinesports.MachineIgnoredRepoRow, error) {
	return nil, nil
}

func (r *lot1aMachineRepo) ListOverviewToolAccountChoices(context.Context, bool, int64) ([]machinesports.OverviewToolAccountChoiceRow, error) {
	return nil, nil
}

func (r *lot1aMachineRepo) ListOverviewQuotas(context.Context, bool, int64) ([]machinesports.OverviewQuotaRow, error) {
	return nil, nil
}

func (r *lot1aMachineRepo) ListOverviewToolAccountAliases(context.Context, bool, int64) ([]machinesports.OverviewAccountAliasRow, error) {
	return nil, nil
}

func (r *lot1aMachineRepo) ListOverviewToolAccounts(context.Context, bool, int64) ([]machinesports.OverviewToolAccountRow, error) {
	return nil, nil
}

func (r *lot1aMachineRepo) ListMachineConfirmedRoots(context.Context, int64) ([]string, error) {
	return nil, nil
}

func (r *lot1aMachineRepo) GetMachineTokenActivity(context.Context, int64) (machinesports.MachineTokenActivityRow, error) {
	return machinesports.MachineTokenActivityRow{}, nil
}

func (r *lot1aMachineRepo) ListMachineOverviewInstallations(context.Context, int64) ([]machinesports.OverviewInstallationRow, error) {
	return nil, nil
}

func (r *lot1aMachineRepo) ListMachineOpenSessions(context.Context, int64, string) ([]machinesports.OverviewMachineSessionRow, error) {
	return nil, nil
}

// --- *spawnCatalogTestMachineRepo ---

func (r *spawnCatalogTestMachineRepo) ListOverviewMachines(context.Context, bool, int64) ([]machinesports.OverviewMachineRow, error) {
	return nil, nil
}

func (r *spawnCatalogTestMachineRepo) ListMachineInventoryChoices(context.Context, []int64) ([]machinesports.MachineInventoryChoiceRow, error) {
	return nil, nil
}

func (r *spawnCatalogTestMachineRepo) ListMachineIgnoredRepos(context.Context, []int64) ([]machinesports.MachineIgnoredRepoRow, error) {
	return nil, nil
}

func (r *spawnCatalogTestMachineRepo) ListOverviewToolAccountChoices(context.Context, bool, int64) ([]machinesports.OverviewToolAccountChoiceRow, error) {
	return nil, nil
}

func (r *spawnCatalogTestMachineRepo) ListOverviewQuotas(context.Context, bool, int64) ([]machinesports.OverviewQuotaRow, error) {
	return nil, nil
}

func (r *spawnCatalogTestMachineRepo) ListOverviewToolAccountAliases(context.Context, bool, int64) ([]machinesports.OverviewAccountAliasRow, error) {
	return nil, nil
}

func (r *spawnCatalogTestMachineRepo) ListOverviewToolAccounts(context.Context, bool, int64) ([]machinesports.OverviewToolAccountRow, error) {
	return nil, nil
}

func (r *spawnCatalogTestMachineRepo) ListMachineConfirmedRoots(context.Context, int64) ([]string, error) {
	return nil, nil
}

func (r *spawnCatalogTestMachineRepo) GetMachineTokenActivity(context.Context, int64) (machinesports.MachineTokenActivityRow, error) {
	return machinesports.MachineTokenActivityRow{}, nil
}

func (r *spawnCatalogTestMachineRepo) ListMachineOverviewInstallations(context.Context, int64) ([]machinesports.OverviewInstallationRow, error) {
	return nil, nil
}

func (r *spawnCatalogTestMachineRepo) ListMachineOpenSessions(context.Context, int64, string) ([]machinesports.OverviewMachineSessionRow, error) {
	return nil, nil
}
