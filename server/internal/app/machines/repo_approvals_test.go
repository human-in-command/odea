package machines

import (
	"context"
	"encoding/json"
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
	installRow       machinesports.MachineInstallationCapsRow
	findInstallErr   error
	updatedInstID    int64
	updatedCaps      []byte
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

func (f *repoApprovalFakeRepo) FindInstallationForRepoApproval(context.Context, int64, string) (machinesports.MachineInstallationCapsRow, error) {
	return f.installRow, f.findInstallErr
}

func (f *repoApprovalFakeRepo) UpdateInstallationCapabilities(_ context.Context, id int64, raw []byte) error {
	f.updatedInstID = id
	f.updatedCaps = raw
	return nil
}

func (f *repoApprovalFakeRepo) ListOwnedActiveMachineNames(context.Context, int64) ([]machinesports.OwnedMachineNameRow, error) {
	return f.ownedMachines, nil
}

func (f *repoApprovalFakeRepo) ListInventoryChoicesForMachines(context.Context, []int64) ([]machinesports.RepoApprovalInventoryChoiceRow, error) {
	return f.inventoryChoices, nil
}

func (f *repoApprovalFakeRepo) ListIgnoredReposForMachines(context.Context, []int64) ([]machinesports.MachineIgnoredRepoRow, error) {
	return f.ignoredRows, nil
}

func (f *repoApprovalFakeRepo) ListInstallationsCapsForMachines(context.Context, []int64) ([]machinesports.MachineInstallationCapsRow, error) {
	return f.installRows, nil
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
}

func TestRecordRepositoryApprovalRefusal_PersistsRequestedAtAndReturnsRecorded(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 30, 0, 0, time.UTC)
	repo := &repoApprovalFakeRepo{
		ownerByMachine: map[int64]int64{10: 2},
		activeTarget:   machinesports.MachineOwnerTarget{MachineID: 10, MachineName: "devbox", OwnerUserID: 2},
		choiceStateErr: domain.ErrNotFound,
		installRow: machinesports.MachineInstallationCapsRow{
			ID:           42,
			MachineID:    10,
			Tool:         "codex",
			Capabilities: []byte(`{"repositories":[{"name":"other","path":"/srv/other"}]}`),
		},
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
	if !res.Recorded || res.MachineID != 10 || res.OwnerUserID != 2 || res.Name != "agora" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if repo.updatedInstID != 42 {
		t.Fatalf("expected installation 42 updated, got %d", repo.updatedInstID)
	}
	var updated map[string]any
	if err := json.Unmarshal(repo.updatedCaps, &updated); err != nil {
		t.Fatalf("unmarshal updated caps: %v", err)
	}
	repos, ok := updated["repositories"].([]any)
	if !ok || len(repos) != 2 {
		t.Fatalf("expected 2 repositories in updated caps, got %v", updated["repositories"])
	}
}

func TestListUnapprovedRepositories_MergesFiltersAndSorts(t *testing.T) {
	tOld := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	tNew := time.Date(2026, 4, 1, 11, 0, 0, 0, time.UTC)
	repo := &repoApprovalFakeRepo{
		ownedMachines: []machinesports.OwnedMachineNameRow{
			{ID: 10, Name: "alpha"},
			{ID: 20, Name: "beta"},
		},
		inventoryChoices: []machinesports.RepoApprovalInventoryChoiceRow{
			{MachineID: 10, Kind: "tool", Key: "excluded_tool", State: "excluded", DecidedAt: tOld},
			{MachineID: 10, Kind: "repository", Key: "/srv/confirmed", State: "confirmed", DecidedAt: tOld},
			{MachineID: 10, Kind: "repository", Key: "/srv/detected", State: "detected", DecidedAt: tOld},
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
					{"name":"zeta","path":"/srv/zeta"}
				]}`),
			},
		},
	}
	svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
	res, err := svc.ListUnapprovedRepositories(context.Background(), 1, []PendingRefusedRepo{
		{MachineID: 20, Key: "/srv/refused", Path: "/srv/refused", Name: "refused", Tool: "claude", RequestedAt: tNew},
		{MachineID: 10, Key: "/srv/confirmed", Path: "/srv/confirmed", Name: "confirmed", Tool: "codex", RequestedAt: tNew},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(res.StaleRefusedKeys) != 3 {
		t.Fatalf("expected 3 stale keys (confirmed, trusted, ignored), got %d: %+v", len(res.StaleRefusedKeys), res.StaleRefusedKeys)
	}
	if len(res.Candidates) != 3 {
		t.Fatalf("expected 3 candidates, got %d: %+v", len(res.Candidates), res.Candidates)
	}
	if res.Candidates[0].Key != "/srv/refused" || res.Candidates[1].Key != "/srv/detected" || res.Candidates[2].Key != "/srv/zeta" {
		t.Fatalf("unexpected candidate order: %+v", res.Candidates)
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
	res, err := svc.ListUnapprovedRepositories(context.Background(), 1, nil)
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
	if got.RequestedAt == nil || !got.RequestedAt.Equal(tReq) {
		t.Fatalf("expected requested_at=%v, got %v", tReq, got.RequestedAt)
	}
}
