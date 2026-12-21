package machines

import (
	"context"
	"errors"
	"testing"
	"time"

	machinesports "odea/server/internal/ports/machines"
)

type machineOverviewFakeRepo struct {
	machines          []machinesports.OverviewMachineRow
	machinesErr       error
	choices           []machinesports.MachineInventoryChoiceRow
	choicesCalled     bool
	ignored           []machinesports.MachineIgnoredRepoRow
	ignoredCalled     bool
	accountChoices    []machinesports.OverviewToolAccountChoiceRow
	quotas            []machinesports.OverviewQuotaRow
	aliases           []machinesports.OverviewAccountAliasRow
	accounts          []machinesports.OverviewToolAccountRow
	accountsErr       error
	rootsByMachine    map[int64][]string
	rootsErr          error
	tokenByMachine    map[int64]machinesports.MachineTokenActivityRow
	tokenErr          error
	instsByMachine    map[int64][]machinesports.OverviewInstallationRow
	instsErr          error
	sessionsByMachine map[int64][]machinesports.OverviewMachineSessionRow
	sessionsErr       error
}

func (f *machineOverviewFakeRepo) ListOverviewMachines(context.Context, bool, int64) ([]machinesports.OverviewMachineRow, error) {
	return f.machines, f.machinesErr
}

func (f *machineOverviewFakeRepo) ListMachineInventoryChoices(context.Context, []int64) ([]machinesports.MachineInventoryChoiceRow, error) {
	f.choicesCalled = true
	return f.choices, nil
}

func (f *machineOverviewFakeRepo) ListMachineIgnoredRepos(context.Context, []int64) ([]machinesports.MachineIgnoredRepoRow, error) {
	f.ignoredCalled = true
	return f.ignored, nil
}

func (f *machineOverviewFakeRepo) ListOverviewToolAccountChoices(context.Context, bool, int64) ([]machinesports.OverviewToolAccountChoiceRow, error) {
	return f.accountChoices, nil
}

func (f *machineOverviewFakeRepo) ListOverviewQuotas(context.Context, bool, int64) ([]machinesports.OverviewQuotaRow, error) {
	return f.quotas, nil
}

func (f *machineOverviewFakeRepo) ListOverviewToolAccountAliases(context.Context, bool, int64) ([]machinesports.OverviewAccountAliasRow, error) {
	return f.aliases, nil
}

func (f *machineOverviewFakeRepo) ListOverviewToolAccounts(context.Context, bool, int64) ([]machinesports.OverviewToolAccountRow, error) {
	return f.accounts, f.accountsErr
}

func (f *machineOverviewFakeRepo) ListMachineConfirmedRoots(_ context.Context, machineID int64) ([]string, error) {
	if f.rootsErr != nil {
		return nil, f.rootsErr
	}
	return f.rootsByMachine[machineID], nil
}

func (f *machineOverviewFakeRepo) GetMachineTokenActivity(_ context.Context, machineID int64) (machinesports.MachineTokenActivityRow, error) {
	if f.tokenErr != nil {
		return machinesports.MachineTokenActivityRow{}, f.tokenErr
	}
	return f.tokenByMachine[machineID], nil
}

func (f *machineOverviewFakeRepo) ListMachineOverviewInstallations(_ context.Context, machineID int64) ([]machinesports.OverviewInstallationRow, error) {
	if f.instsErr != nil {
		return nil, f.instsErr
	}
	return f.instsByMachine[machineID], nil
}

func (f *machineOverviewFakeRepo) ListMachineOpenSessions(_ context.Context, machineID int64, _ string) ([]machinesports.OverviewMachineSessionRow, error) {
	if f.sessionsErr != nil {
		return nil, f.sessionsErr
	}
	return f.sessionsByMachine[machineID], nil
}

func TestGetMachinesOverviewSnapshotEmptyMachinesStillLoadsToolAccounts(t *testing.T) {
	repo := &machineOverviewFakeRepo{
		accountChoices: []machinesports.OverviewToolAccountChoiceRow{{ToolAccountID: 7, Kind: "manual_only", State: "confirmed"}},
		quotas:         []machinesports.OverviewQuotaRow{{ToolAccountID: 7, Scope: "account", WindowName: "5h"}},
		aliases:        []machinesports.OverviewAccountAliasRow{{ToolAccountID: 7, Machine: "workstation", SetByUser: "alice"}},
		accounts:       []machinesports.OverviewToolAccountRow{{ID: 7, Provider: "anthropic", Label: "Alice Pro"}},
	}
	svc := NewService(Stores{Overview: repo, OverviewInventory: repo, OverviewAccounts: repo})

	snap, err := svc.GetMachinesOverviewSnapshot(context.Background(), false, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.choicesCalled || repo.ignoredCalled {
		t.Fatalf("expected machine-scoped queries to be skipped when no machines exist")
	}
	if len(snap.Machines) != 0 || len(snap.DetailsByMachine) != 0 {
		t.Fatalf("expected empty machine details, got %d machines", len(snap.Machines))
	}
	if len(snap.ToolAccounts) != 1 || len(snap.AccountChoices) != 1 || len(snap.Quotas) != 1 || len(snap.AccountAliases) != 1 {
		t.Fatalf("expected account data to be loaded even with zero machines")
	}
}

func TestGetMachinesOverviewSnapshotFullAggregation(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	repo := &machineOverviewFakeRepo{
		machines: []machinesports.OverviewMachineRow{
			{ID: 10, Name: "devbox", Kind: "machine", OwnerUserID: 1, OwnerLogin: "alice"},
		},
		choices: []machinesports.MachineInventoryChoiceRow{{MachineID: 10, Kind: "tool", Key: "codex", State: "confirmed"}},
		ignored: []machinesports.MachineIgnoredRepoRow{{MachineID: 10, Key: "/tmp/ignored"}},
		rootsByMachine: map[int64][]string{
			10: {"/srv/repos"},
		},
		tokenByMachine: map[int64]machinesports.MachineTokenActivityRow{
			10: {LastUsedAt: &now, AccessCut: false},
		},
		instsByMachine: map[int64][]machinesports.OverviewInstallationRow{
			10: {{ID: 21, Tool: "codex", CompatStatus: "compatible"}},
		},
		sessionsByMachine: map[int64][]machinesports.OverviewMachineSessionRow{
			10: {{SessionID: 42, Code: "ab12c", AgentName: "codex-1", Handle: "codex-1@devbox", AgentType: "codex"}},
		},
	}
	svc := NewService(Stores{Overview: repo, OverviewInventory: repo, OverviewAccounts: repo})

	snap, err := svc.GetMachinesOverviewSnapshot(context.Background(), true, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !repo.choicesCalled || !repo.ignoredCalled {
		t.Fatalf("expected machine-scoped inventory queries to be called")
	}
	detail, ok := snap.DetailsByMachine[10]
	if !ok {
		t.Fatalf("expected detail for machine 10")
	}
	if len(detail.ConfirmedRoots) != 1 || len(detail.Installations) != 1 || len(detail.OpenSessions) != 1 {
		t.Fatalf("unexpected detail counts: %+v", detail)
	}
	if detail.TokenActivity.LastUsedAt == nil || !detail.TokenActivity.LastUsedAt.Equal(now) {
		t.Fatalf("unexpected token activity: %+v", detail.TokenActivity)
	}
	if len(snap.AllOpenSessionIDs) != 1 || snap.AllOpenSessionIDs[0] != 42 {
		t.Fatalf("unexpected AllOpenSessionIDs: %+v", snap.AllOpenSessionIDs)
	}
}

func TestGetMachinesOverviewSnapshotBestEffortErrors(t *testing.T) {
	boom := errors.New("db unavailable")
	repo := &machineOverviewFakeRepo{
		machines:    []machinesports.OverviewMachineRow{{ID: 10, Name: "devbox"}},
		accountsErr: boom,
		rootsErr:    boom,
		tokenErr:    boom,
		instsErr:    boom,
		sessionsErr: boom,
	}
	svc := NewService(Stores{Overview: repo, OverviewInventory: repo, OverviewAccounts: repo})

	snap, err := svc.GetMachinesOverviewSnapshot(context.Background(), false, 2)
	if err != nil {
		t.Fatalf("expected best-effort nil error, got %v", err)
	}
	detail, ok := snap.DetailsByMachine[10]
	if !ok {
		t.Fatalf("expected detail entry for machine 10")
	}
	if len(detail.ConfirmedRoots) != 0 || len(detail.Installations) != 0 || len(detail.OpenSessions) != 0 {
		t.Fatalf("expected empty slices on per-machine errors, got %+v", detail)
	}
}
