package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

var _ machinesports.RepoApprovals = (*fakeMachineRepo)(nil)

func (f *fakeMachineRepo) GetMachineOwnerUserID(context.Context, int64) (int64, error) {
	return 0, domain.ErrNotFound
}

func (f *fakeMachineRepo) FindActiveMachineForApproval(context.Context, int64, string, int64) (machinesports.MachineOwnerTarget, error) {
	return machinesports.MachineOwnerTarget{}, domain.ErrNotFound
}

func (f *fakeMachineRepo) GetRepositoryInventoryChoiceState(context.Context, int64, string) (string, error) {
	return "", domain.ErrNotFound
}

func (f *fakeMachineRepo) ListIgnoredRepoKeysForMachine(context.Context, int64) ([]string, error) {
	return nil, nil
}

func (f *fakeMachineRepo) FindInstallationForRepoApproval(context.Context, int64, string) (machinesports.MachineInstallationCapsRow, error) {
	return machinesports.MachineInstallationCapsRow{}, domain.ErrNotFound
}

func (f *fakeMachineRepo) UpdateInstallationCapabilities(context.Context, int64, []byte) error {
	return nil
}

func (f *fakeMachineRepo) ListOwnedActiveMachineNames(context.Context, int64) ([]machinesports.OwnedMachineNameRow, error) {
	return nil, nil
}

func (f *fakeMachineRepo) ListInventoryChoicesForMachines(context.Context, []int64) ([]machinesports.RepoApprovalInventoryChoiceRow, error) {
	return nil, nil
}

func (f *fakeMachineRepo) ListIgnoredReposForMachines(context.Context, []int64) ([]machinesports.MachineIgnoredRepoRow, error) {
	return nil, nil
}

func (f *fakeMachineRepo) ListInstallationsCapsForMachines(context.Context, []int64) ([]machinesports.MachineInstallationCapsRow, error) {
	return nil, nil
}

func (f *fakeMachineRepo) IsLiaisonSession(context.Context, int64) (bool, error) {
	return false, nil
}

func (f *fakeMachineRepo) FindMachineByOwnerAndNameForProposal(context.Context, int64, string) (machinesports.ProposalMachineTarget, error) {
	return machinesports.ProposalMachineTarget{}, domain.ErrNotFound
}

func (f *fakeMachineRepo) UpsertProposedRepositoryChoice(context.Context, int64, string, *string, time.Time, string) (machinesports.ProposedRepoUpsertResult, error) {
	return machinesports.ProposedRepoUpsertResult{}, nil
}
