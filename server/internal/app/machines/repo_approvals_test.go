package machines

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

type repoApprovalFakeRepo struct {
	ownerByMachine   map[int64]int64
	activeTarget     machinesports.MachineOwnerTarget
	findTargetErr    error
	choiceState      string
	choiceStateErr   error
	ignoredKeys      []string
	ownedMachines    []machinesports.OwnedMachineNameRow
	inventoryChoices []machinesports.RepoApprovalInventoryChoiceRow
	ignoredRows      []machinesports.MachineIgnoredRepoRow
	installRows      []machinesports.MachineInstallationCapsRow
	isLiaison        bool
	isLiaisonErr     error
	proposalTarget   machinesports.ProposalMachineTarget
	proposalTargetEr error
	upsertRes        machinesports.ProposedRepoUpsertResult
	upsertErr        error
	upsertCalls      int
	lastUpsertKey    string
	lastUpsertName   *string
}

func (f *repoApprovalFakeRepo) GetMachineOwnerUserID(_ context.Context, machineID int64) (int64, error) {
	if oid, ok := f.ownerByMachine[machineID]; ok {
		return oid, nil
	}
	return 0, domain.ErrNotFound
}

func (f *repoApprovalFakeRepo) FindActiveMachineForApproval(context.Context, int64, string, int64) (machinesports.MachineOwnerTarget, error) {
	return f.activeTarget, f.findTargetErr
}

func (f *repoApprovalFakeRepo) GetRepositoryInventoryChoiceState(context.Context, int64, string) (string, error) {
	return f.choiceState, f.choiceStateErr
}

func (f *repoApprovalFakeRepo) ListIgnoredRepoKeysForMachine(context.Context, int64) ([]string, error) {
	return f.ignoredKeys, nil
}

func (f *repoApprovalFakeRepo) LoadRepoInventory(context.Context, int64) (machinesports.RepoInventorySnapshot, error) {
	return machinesports.RepoInventorySnapshot{
		Machines: f.ownedMachines, Choices: f.inventoryChoices, Ignored: f.ignoredRows, Installations: f.installRows,
	}, nil
}

func (f *repoApprovalFakeRepo) ListInventoryChoicesForMachines(context.Context, []int64) ([]machinesports.RepoApprovalInventoryChoiceRow, error) {
	return f.inventoryChoices, nil
}

func (f *repoApprovalFakeRepo) IsLiaisonSession(context.Context, int64) (bool, error) {
	return f.isLiaison, f.isLiaisonErr
}

func (f *repoApprovalFakeRepo) FindMachineByOwnerAndNameForProposal(context.Context, int64, string) (machinesports.ProposalMachineTarget, error) {
	return f.proposalTarget, f.proposalTargetEr
}

func (f *repoApprovalFakeRepo) UpsertProposedRepositoryChoice(
	_ context.Context,
	_ int64,
	canonicalKey string,
	requestedName *string,
	now time.Time,
	_ string,
) (machinesports.ProposedRepoUpsertResult, error) {
	f.upsertCalls++
	f.lastUpsertKey = canonicalKey
	f.lastUpsertName = requestedName
	if f.upsertErr != nil {
		return machinesports.ProposedRepoUpsertResult{}, f.upsertErr
	}
	if f.upsertRes.State != "" {
		return f.upsertRes, nil
	}
	ts := now
	return machinesports.ProposedRepoUpsertResult{
		Updated:       true,
		State:         "detected",
		RequestedAt:   &ts,
		RequestedName: requestedName,
	}, nil
}

func TestRecordRepositoryApprovalRefusal_SkipsConfirmedExcludedAndIgnored(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)

	for _, state := range []string{"confirmed", "excluded"} {
		repo := &repoApprovalFakeRepo{
			activeTarget: machinesports.MachineOwnerTarget{MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
			choiceState:  state,
		}
		svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
		res, err := svc.RecordRepositoryApprovalRefusal(context.Background(), RepoApprovalRefusalInput{
			ActorUserID: 1,
			MachineName: "devbox",
			Tool:        "codex",
			RawPath:     "/srv/repos/app",
			Now:         now,
		})
		if err != nil || res.Recorded {
			t.Fatalf("state=%s: expected Recorded=false, err=nil; got recorded=%v err=%v", state, res.Recorded, err)
		}
	}

	repoIgnored := &repoApprovalFakeRepo{
		activeTarget:   machinesports.MachineOwnerTarget{MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
		choiceStateErr: domain.ErrNotFound,
		ignoredKeys:    []string{"/srv/repos/ignored"},
	}
	svc := NewService(Stores{RepoApprovals: repoIgnored, RepoInventory: repoIgnored, RepoProposals: repoIgnored})
	res, err := svc.RecordRepositoryApprovalRefusal(context.Background(), RepoApprovalRefusalInput{
		ActorUserID: 1,
		MachineName: "devbox",
		Tool:        "codex",
		RawPath:     "/srv/repos/ignored",
		Now:         now,
	})
	if err != nil || res.Recorded {
		t.Fatalf("ignored: expected Recorded=false, err=nil; got recorded=%v err=%v", res.Recorded, err)
	}
	if repoIgnored.upsertCalls != 0 {
		t.Fatalf("ignored: expected no request upsert, got %d", repoIgnored.upsertCalls)
	}
}

func TestRecordRepositoryApprovalRefusal_PersistsRequestAsProposalDoes(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 30, 0, 0, time.UTC)
	repo := &repoApprovalFakeRepo{
		ownerByMachine: map[int64]int64{10: 2},
		activeTarget:   machinesports.MachineOwnerTarget{MachineID: 10, MachineName: "devbox", OwnerUserID: 2},
		choiceStateErr: domain.ErrNotFound,
	}
	svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
	res, err := svc.RecordRepositoryApprovalRefusal(context.Background(), RepoApprovalRefusalInput{
		ActorMachineID: 10,
		Tool:           "codex",
		RawPath:        "/srv/repos/agora",
		Now:            now,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Recorded || res.MachineID != 10 || res.OwnerUserID != 2 || res.Name != "agora" || !res.RequestedAt.Equal(now) {
		t.Fatalf("unexpected result: %+v", res)
	}
	if repo.upsertCalls != 1 || repo.lastUpsertKey != "/srv/repos/agora" || repo.lastUpsertName != nil {
		t.Fatalf("expected one request upsert for agora, got calls=%d key=%q", repo.upsertCalls, repo.lastUpsertKey)
	}
}

func TestListUnapprovedRepositories_OnlyRequestedRepositoriesAreCards(t *testing.T) {
	tOld := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	tNew := time.Date(2026, 4, 1, 11, 0, 0, 0, time.UTC)
	repo := &repoApprovalFakeRepo{
		ownedMachines: []machinesports.OwnedMachineNameRow{
			{ID: 10, Name: "alpha"},
			{ID: 20, Name: "beta"},
		},
		inventoryChoices: []machinesports.RepoApprovalInventoryChoiceRow{
			{MachineID: 10, Kind: "tool", Key: "excluded_tool", State: "excluded", DecidedAt: tOld},
			{MachineID: 10, Kind: "repository", Key: "/srv/confirmed", State: "confirmed", DecidedAt: tOld, RequestedAt: &tOld},
			{MachineID: 10, Kind: "repository", Key: "/srv/requested", State: "detected", DecidedAt: tNew, RequestedAt: &tNew},
			{MachineID: 20, Kind: "repository", Key: "/srv/refused", State: "detected", DecidedAt: tNew, RequestedAt: &tNew},
			{MachineID: 10, Kind: "trusted_root", Key: "/srv/trusted", State: "confirmed", DecidedAt: tOld},
		},
		ignoredRows: []machinesports.MachineIgnoredRepoRow{
			{MachineID: 10, Key: "/srv/ignored"},
		},
		installRows: []machinesports.MachineInstallationCapsRow{
			{
				MachineID:    10,
				Tool:         "excluded_tool",
				Capabilities: []byte(`{"repositories":[{"name":"hidden","path":"/srv/hidden"}]}`),
			},
			{
				MachineID:    10,
				Tool:         "absent_tool",
				Capabilities: []byte(`{"state":"absent","repositories":[{"name":"gone","path":"/srv/gone"}]}`),
			},
			{
				MachineID: 10,
				Tool:      "codex",
				Capabilities: []byte(`{"repositories":[
					{"name":"confirmed","path":"/srv/confirmed"},
					{"name":"trusted","path":"/srv/trusted/sub"},
					{"name":"ignored","path":"/srv/ignored"},
					{"name":"zeta","path":"/srv/zeta"},
					{"name":"legacy","path":"/srv/legacy","requested_at":"2026-04-01T10:30:00Z"}
				]}`),
			},
		},
	}
	svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
	res, err := svc.ListUnapprovedRepositories(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Candidates) != 3 {
		t.Fatalf("expected 3 candidates (2 requests and 1 legacy request), got %d: %+v", len(res.Candidates), res.Candidates)
	}
	want := []string{"/srv/requested", "/srv/refused", "/srv/legacy"}
	for i, key := range want {
		if res.Candidates[i].Key != key {
			t.Fatalf("candidate %d: expected %q, got %q (%+v)", i, key, res.Candidates[i].Key, res.Candidates)
		}
	}
	if res.MachineNames[10] != "alpha" || res.MachineNames[20] != "beta" {
		t.Fatalf("expected machine names of every owned machine, got %+v", res.MachineNames)
	}
}

func TestListUnapprovedRepositories_DeclaredWithoutRequestIsNotACard(t *testing.T) {
	repo := &repoApprovalFakeRepo{
		ownedMachines: []machinesports.OwnedMachineNameRow{{ID: 10, Name: "alpha"}},
		installRows: []machinesports.MachineInstallationCapsRow{
			{
				MachineID:    10,
				Tool:         "codex",
				Capabilities: []byte(`{"repositories":[{"name":"scratch","path":"/srv/scratch"}]}`),
			},
		},
	}
	svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
	res, err := svc.ListUnapprovedRepositories(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Candidates) != 0 {
		t.Fatalf("expected no card for a folder only declared by the scan, got %+v", res.Candidates)
	}
}

func TestRefusedRepositoryRequestSurvivesDeclarationUntilAnswered(t *testing.T) {
	now := time.Date(2026, 4, 3, 8, 0, 0, 0, time.UTC)
	declaration := []machinesports.MachineInstallationCapsRow{
		{
			MachineID:    10,
			Tool:         "codex",
			Capabilities: []byte(`{"repositories":[{"name":"app","path":"/srv/repos/app"}]}`),
		},
	}
	repo := &repoApprovalFakeRepo{
		ownedMachines:  []machinesports.OwnedMachineNameRow{{ID: 10, Name: "alpha"}},
		activeTarget:   machinesports.MachineOwnerTarget{MachineID: 10, MachineName: "alpha", OwnerUserID: 1},
		choiceStateErr: domain.ErrNotFound,
		installRows:    declaration,
	}
	svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
	res, err := svc.RecordRepositoryApprovalRefusal(context.Background(), RepoApprovalRefusalInput{
		ActorUserID: 1,
		MachineName: "alpha",
		Tool:        "codex",
		DecidedBy:   "agent",
		RawPath:     "/srv/repos/app",
		Now:         now,
	})
	if err != nil || !res.Recorded {
		t.Fatalf("expected the refusal recorded, got recorded=%v err=%v", res.Recorded, err)
	}
	repo.inventoryChoices = append(repo.inventoryChoices, machinesports.RepoApprovalInventoryChoiceRow{
		MachineID:     10,
		Kind:          "repository",
		Key:           repo.lastUpsertKey,
		State:         "detected",
		DecidedAt:     now,
		RequestedAt:   &res.RequestedAt,
		RequestedName: repo.lastUpsertName,
	})

	repo.installRows = declaration
	list, err := svc.ListUnapprovedRepositories(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Candidates) != 1 || list.Candidates[0].Key != "/srv/repos/app" || !list.Candidates[0].RequestedAt.Equal(now) {
		t.Fatalf("expected the request to survive the next declaration, got %+v", list.Candidates)
	}

	repo.inventoryChoices[0].State = "confirmed"
	list, err = svc.ListUnapprovedRepositories(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Candidates) != 0 {
		t.Fatalf("expected the card gone once the owner confirmed, got %+v", list.Candidates)
	}
}

func TestListUnapprovedRepositories_TrustedRootAndRequestedName(t *testing.T) {
	tReq := time.Date(2026, 4, 2, 9, 0, 0, 0, time.UTC)
	customName := "Plain Folder Project"
	repo := &repoApprovalFakeRepo{
		ownedMachines: []machinesports.OwnedMachineNameRow{
			{ID: 10, Name: "alpha"},
		},
		inventoryChoices: []machinesports.RepoApprovalInventoryChoiceRow{
			{MachineID: 10, Kind: "trusted_root", Key: "/srv/trusted", State: "confirmed", DecidedAt: tReq},
			{
				MachineID:     10,
				Kind:          "repository",
				Key:           "/srv/trusted/requested-plain",
				State:         "detected",
				DecidedAt:     tReq,
				RequestedAt:   &tReq,
				RequestedName: &customName,
			},
		},
		installRows: []machinesports.MachineInstallationCapsRow{
			{
				MachineID: 10,
				Tool:      "codex",
				Capabilities: []byte(`{"repositories":[
					{"name":"unrequested-sub","path":"/srv/trusted/unrequested-sub"},
					{"name":"requested-plain","path":"/srv/trusted/requested-plain"}
				]}`),
			},
		},
	}
	svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
	res, err := svc.ListUnapprovedRepositories(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Candidates) != 1 {
		t.Fatalf("expected 1 candidate (requested under trusted_root only), got %d: %+v", len(res.Candidates), res.Candidates)
	}
	got := res.Candidates[0]
	if got.Key != "/srv/trusted/requested-plain" {
		t.Fatalf("unexpected candidate key %q", got.Key)
	}
	if got.Name != customName {
		t.Fatalf("expected requested_name %q, got %q", customName, got.Name)
	}
	if !got.RequestedAt.Equal(tReq) {
		t.Fatalf("expected requested_at=%v, got %v", tReq, got.RequestedAt)
	}
}

func TestRecordRepositoryApprovalRefusal_KeepsProposedName(t *testing.T) {
	now := time.Date(2026, 4, 1, 13, 0, 0, 0, time.UTC)
	proposed := "Odea Repo"
	repo := &repoApprovalFakeRepo{
		activeTarget:   machinesports.MachineOwnerTarget{MachineID: 10, MachineName: "devbox", OwnerUserID: 1},
		choiceStateErr: domain.ErrNotFound,
		upsertRes: machinesports.ProposedRepoUpsertResult{
			Updated:       true,
			State:         "detected",
			RequestedAt:   &now,
			RequestedName: &proposed,
		},
	}
	svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
	res, err := svc.RecordRepositoryApprovalRefusal(context.Background(), RepoApprovalRefusalInput{
		ActorUserID: 1,
		MachineName: "devbox",
		Tool:        "codex",
		RawPath:     "/srv/repos/odea",
		Now:         now,
	})
	if err != nil || !res.Recorded {
		t.Fatalf("expected the refusal recorded, got recorded=%v err=%v", res.Recorded, err)
	}
	if repo.lastUpsertName != nil {
		t.Fatalf("a refusal must not replace the proposed name, sent %q", *repo.lastUpsertName)
	}
	if res.Name != proposed {
		t.Fatalf("expected the proposed name %q, got %q", proposed, res.Name)
	}
}

func TestListUnapprovedRepositories_TrustedRootConfirmedBeforeRequestLeavesCard(t *testing.T) {
	tReq := time.Date(2026, 4, 2, 9, 0, 0, 0, time.UTC)
	repo := &repoApprovalFakeRepo{
		ownedMachines: []machinesports.OwnedMachineNameRow{{ID: 10, Name: "alpha"}},
		inventoryChoices: []machinesports.RepoApprovalInventoryChoiceRow{
			{MachineID: 10, Kind: "trusted_root", Key: "/srv/work", State: "confirmed", DecidedAt: tReq.Add(-time.Hour)},
			{MachineID: 10, Kind: "repository", Key: "/srv/work/app", State: "detected", DecidedAt: tReq, RequestedAt: &tReq},
		},
	}
	svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
	res, err := svc.ListUnapprovedRepositories(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Candidates) != 1 || res.Candidates[0].Key != "/srv/work/app" {
		t.Fatalf("expected the request under a root confirmed before it to stay a card, got %+v", res.Candidates)
	}
}

func TestListUnapprovedRepositories_TrustedRootConfirmedAfterRequestCoversIt(t *testing.T) {
	tReq := time.Date(2026, 4, 2, 9, 0, 0, 0, time.UTC)
	repo := &repoApprovalFakeRepo{
		ownedMachines: []machinesports.OwnedMachineNameRow{{ID: 10, Name: "alpha"}},
		inventoryChoices: []machinesports.RepoApprovalInventoryChoiceRow{
			{MachineID: 10, Kind: "repository", Key: "/srv/work/app", State: "detected", DecidedAt: tReq, RequestedAt: &tReq},
			{MachineID: 10, Kind: "trusted_root", Key: "/srv/work", State: "confirmed", DecidedAt: tReq.Add(time.Hour)},
		},
	}
	svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
	res, err := svc.ListUnapprovedRepositories(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Candidates) != 0 {
		t.Fatalf("expected the request under a root confirmed after it to leave the list, got %+v", res.Candidates)
	}
}
