package machines

import (
	"context"
	"errors"
	"testing"

	machinesports "odea/server/internal/ports/machines"
)

type unreadInventory struct {
	*repoApprovalFakeRepo
	err error
}

func (r unreadInventory) LoadRepoInventory(context.Context, int64) (machinesports.RepoInventorySnapshot, error) {
	return machinesports.RepoInventorySnapshot{}, r.err
}

func TestUnreadRepositoryChoicesAreNotTakenForNone(t *testing.T) {
	t.Parallel()
	down := errors.New("store down")
	repo := unreadInventory{
		repoApprovalFakeRepo: &repoApprovalFakeRepo{ownedMachines: []machinesports.OwnedMachineNameRow{{ID: 10, Name: "alpha"}}},
		err:                  down,
	}
	svc := NewService(Stores{RepoApprovals: repo, RepoInventory: repo, RepoProposals: repo})
	res, err := svc.ListUnapprovedRepositories(context.Background(), 1, []PendingRefusedRepo{{MachineID: 10, Key: "/srv/a", Path: "/srv/a"}})
	if !errors.Is(err, down) || len(res.Candidates) != 0 {
		t.Fatalf("candidates = %+v, err = %v", res.Candidates, err)
	}
}
