package machines

import (
	"context"
	"fmt"
	"log/slog"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type MachineOverviewDetail struct {
	Machine        machinesports.OverviewMachineRow
	ConfirmedRoots []string
	TokenActivity  machinesports.MachineTokenActivityRow
	Installations  []machinesports.OverviewInstallationRow
	OpenSessions   []machinesports.OverviewMachineSessionRow
	Unread         []apiv3.UnreadPart
}

type MachinesOverviewSnapshot struct {
	Machines          []machinesports.OverviewMachineRow
	LaunchRules       map[int64]*domain.OwnerLaunchRules
	LaunchRulesUnread map[int64]apiv3.UnreadPart
	Choices           []machinesports.MachineInventoryChoiceRow
	IgnoredRepos      []machinesports.MachineIgnoredRepoRow
	AccountChoices    []machinesports.OverviewToolAccountChoiceRow
	Quotas            []machinesports.OverviewQuotaRow
	AccountAliases    []machinesports.OverviewAccountAliasRow
	ToolAccounts      []machinesports.OverviewToolAccountRow
	DetailsByMachine  map[int64]MachineOverviewDetail
	AllOpenSessionIDs []int64
	Unread            []apiv3.UnreadPart

	PendingProjectCommands map[int64]int
}

// GetMachinesOverviewSnapshot loads the machines overview projection. The list of
// machines carries the answer: its failure is returned. Any other read that fails
// leaves its part empty and names it in Unread, of the snapshot or of the machine.
func (s *Service) GetMachinesOverviewSnapshot(ctx context.Context, userID int64) (MachinesOverviewSnapshot, error) {
	snap, err := s.listMachines(ctx, userID)
	if err != nil {
		return MachinesOverviewSnapshot{}, err
	}
	unread := shared.NewUnreadParts(s.stores.Logger)
	if len(snap.Machines) > 0 {
		s.loadMachineInventory(ctx, &snap, unread)
	}
	s.loadOverviewAccounts(ctx, &snap, userID, unread)
	s.loadPendingProjectCommands(ctx, &snap, userID, unread)
	snap.Unread = unread.List()

	snap.LaunchRules, snap.LaunchRulesUnread = s.readLaunchRules(ctx, snap.Machines)
	s.loadMachineDetails(ctx, &snap)
	return snap, nil
}

func (s *Service) GetMachinesLaunchFactsSnapshot(ctx context.Context, userID int64) (MachinesOverviewSnapshot, error) {
	snap, err := s.listMachines(ctx, userID)
	if err != nil {
		return MachinesOverviewSnapshot{}, err
	}
	s.loadMachineDetails(ctx, &snap)
	return snap, nil
}

func (s *Service) listMachines(ctx context.Context, userID int64) (MachinesOverviewSnapshot, error) {
	machines, err := s.stores.Overview.ListOverviewMachines(ctx, userID)
	if err != nil {
		return MachinesOverviewSnapshot{}, fmt.Errorf("list overview machines: %w", err)
	}
	return MachinesOverviewSnapshot{
		Machines:         machines,
		DetailsByMachine: make(map[int64]MachineOverviewDetail),
	}, nil
}

func (s *Service) loadMachineDetails(ctx context.Context, snap *MachinesOverviewSnapshot) {
	for _, mr := range snap.Machines {
		detail := s.loadMachineOverviewDetail(ctx, mr)
		if rules, listed := snap.LaunchRules[mr.OwnerUserID]; listed && rules == nil {
			detail.Unread = appendUnreadPart(detail.Unread, snap.LaunchRulesUnread[mr.OwnerUserID])
		}
		snap.DetailsByMachine[mr.ID] = detail
		for _, sr := range detail.OpenSessions {
			if sr.SessionID > 0 {
				snap.AllOpenSessionIDs = append(snap.AllOpenSessionIDs, sr.SessionID)
			}
		}
	}
}

func (s *Service) loadMachineInventory(ctx context.Context, snap *MachinesOverviewSnapshot, unread *shared.UnreadParts) {
	mIDs := make([]int64, 0, len(snap.Machines))
	for _, mr := range snap.Machines {
		mIDs = append(mIDs, mr.ID)
	}
	choices, err := s.stores.OverviewInventory.ListMachineInventoryChoices(ctx, mIDs)
	if unread.Read(ctx, apiv3.UnreadPartMachineChoices, err) {
		snap.Choices = choices
	}
	ignored, err := s.stores.OverviewInventory.ListMachineIgnoredRepos(ctx, mIDs)
	if unread.Read(ctx, apiv3.UnreadPartIgnoredRepositories, err) {
		snap.IgnoredRepos = ignored
	}
}

func (s *Service) loadOverviewAccounts(ctx context.Context, snap *MachinesOverviewSnapshot, userID int64, unread *shared.UnreadParts) {
	accChoices, err := s.stores.OverviewAccounts.ListOverviewToolAccountChoices(ctx, userID)
	if unread.Read(ctx, apiv3.UnreadPartAccountChoices, err) {
		snap.AccountChoices = accChoices
	}
	quotas, err := s.stores.OverviewAccounts.ListOverviewQuotas(ctx, userID)
	if unread.Read(ctx, apiv3.UnreadPartQuotas, err) {
		snap.Quotas = quotas
	}
	aliases, err := s.stores.OverviewAccounts.ListOverviewToolAccountAliases(ctx, userID)
	if unread.Read(ctx, apiv3.UnreadPartAccountAliases, err) {
		snap.AccountAliases = aliases
	}
	accounts, err := s.stores.OverviewAccounts.ListOverviewToolAccounts(ctx, userID)
	if unread.Read(ctx, apiv3.UnreadPartToolAccounts, err) {
		snap.ToolAccounts = accounts
	}
}

func (s *Service) loadMachineOverviewDetail(ctx context.Context, mr machinesports.OverviewMachineRow) MachineOverviewDetail {
	detail := MachineOverviewDetail{
		Machine:        mr,
		ConfirmedRoots: make([]string, 0),
	}
	unread := shared.NewUnreadParts(s.stores.Logger)
	machine := slog.Int64("machine_id", mr.ID)
	roots, err := s.stores.Overview.ListMachineConfirmedRoots(ctx, mr.ID)
	if unread.Read(ctx, apiv3.UnreadPartConfirmedRoots, err, machine) && roots != nil {
		detail.ConfirmedRoots = roots
	}
	tok, err := s.stores.Overview.GetMachineTokenActivity(ctx, mr.ID)
	if unread.Read(ctx, apiv3.UnreadPartTokenActivity, err, machine) {
		detail.TokenActivity = tok
	}
	insts, err := s.stores.Overview.ListMachineOverviewInstallations(ctx, mr.ID)
	if unread.Read(ctx, apiv3.UnreadPartInstallations, err, machine) {
		detail.Installations = insts
	}
	sessions, err := s.stores.Overview.ListMachineOpenSessions(ctx, mr.ID, mr.Name)
	if unread.Read(ctx, apiv3.UnreadPartOpenSessions, err, machine) {
		detail.OpenSessions = sessions
	}
	detail.Unread = unread.List()
	return detail
}
