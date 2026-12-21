package machines

import (
	"context"

	machinesports "odea/server/internal/ports/machines"
)

// MachineOverviewDetail holds the per-machine projections for GET /api/v3/machines.
type MachineOverviewDetail struct {
	Machine        machinesports.OverviewMachineRow
	ConfirmedRoots []string
	TokenActivity  machinesports.MachineTokenActivityRow
	Installations  []machinesports.OverviewInstallationRow
	OpenSessions   []machinesports.OverviewMachineSessionRow
}

// MachinesOverviewSnapshot bundles all read projections needed by GET /api/v3/machines.
type MachinesOverviewSnapshot struct {
	Machines          []machinesports.OverviewMachineRow
	Choices           []machinesports.MachineInventoryChoiceRow
	IgnoredRepos      []machinesports.MachineIgnoredRepoRow
	AccountChoices    []machinesports.OverviewToolAccountChoiceRow
	Quotas            []machinesports.OverviewQuotaRow
	AccountAliases    []machinesports.OverviewAccountAliasRow
	ToolAccounts      []machinesports.OverviewToolAccountRow
	DetailsByMachine  map[int64]MachineOverviewDetail
	AllOpenSessionIDs []int64
}

// GetMachinesOverviewSnapshot loads the machines overview projection using best-effort reads
// matching the legacy handler contract.
func (s *Service) GetMachinesOverviewSnapshot(ctx context.Context, platformAdmin bool, userID int64) (MachinesOverviewSnapshot, error) {
	snap := MachinesOverviewSnapshot{
		DetailsByMachine: make(map[int64]MachineOverviewDetail),
	}

	if machines, err := s.stores.Overview.ListOverviewMachines(ctx, platformAdmin, userID); err == nil {
		snap.Machines = machines
	}
	if len(snap.Machines) > 0 {
		mIDs := make([]int64, 0, len(snap.Machines))
		for _, mr := range snap.Machines {
			mIDs = append(mIDs, mr.ID)
		}
		if choices, err := s.stores.OverviewInventory.ListMachineInventoryChoices(ctx, mIDs); err == nil {
			snap.Choices = choices
		}
		if ignored, err := s.stores.OverviewInventory.ListMachineIgnoredRepos(ctx, mIDs); err == nil {
			snap.IgnoredRepos = ignored
		}
	}

	if accChoices, err := s.stores.OverviewAccounts.ListOverviewToolAccountChoices(ctx, platformAdmin, userID); err == nil {
		snap.AccountChoices = accChoices
	}
	if quotas, err := s.stores.OverviewAccounts.ListOverviewQuotas(ctx, platformAdmin, userID); err == nil {
		snap.Quotas = quotas
	}
	if aliases, err := s.stores.OverviewAccounts.ListOverviewToolAccountAliases(ctx, platformAdmin, userID); err == nil {
		snap.AccountAliases = aliases
	}
	if accounts, err := s.stores.OverviewAccounts.ListOverviewToolAccounts(ctx, platformAdmin, userID); err == nil {
		snap.ToolAccounts = accounts
	}

	for _, mr := range snap.Machines {
		detail := s.loadMachineOverviewDetail(ctx, mr)
		snap.DetailsByMachine[mr.ID] = detail
		for _, sr := range detail.OpenSessions {
			if sr.SessionID > 0 {
				snap.AllOpenSessionIDs = append(snap.AllOpenSessionIDs, sr.SessionID)
			}
		}
	}
	return snap, nil
}

func (s *Service) loadMachineOverviewDetail(ctx context.Context, mr machinesports.OverviewMachineRow) MachineOverviewDetail {
	detail := MachineOverviewDetail{
		Machine:        mr,
		ConfirmedRoots: make([]string, 0),
	}
	if roots, err := s.stores.Overview.ListMachineConfirmedRoots(ctx, mr.ID); err == nil && roots != nil {
		detail.ConfirmedRoots = roots
	}
	if tok, err := s.stores.Overview.GetMachineTokenActivity(ctx, mr.ID); err == nil {
		detail.TokenActivity = tok
	}
	if insts, err := s.stores.Overview.ListMachineOverviewInstallations(ctx, mr.ID); err == nil {
		detail.Installations = insts
	}
	if sessions, err := s.stores.Overview.ListMachineOpenSessions(ctx, mr.ID, mr.Name); err == nil {
		detail.OpenSessions = sessions
	}
	return detail
}
