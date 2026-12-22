package orchestration

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type batchedReadsHandoffReturnStub struct {
	orchestrationports.HandoffReturnRepository
	returns    map[int64]time.Time
	batchCalls int
	gotIDs     []int64
}

func (r *batchedReadsHandoffReturnStub) ListHandoffReturnTimestamps(_ context.Context, ids []int64) (map[int64]time.Time, error) {
	r.batchCalls++
	r.gotIDs = ids
	return r.returns, nil
}

// One batched read gives the return status of every done handoff, and only of the done
// ones (#1435): the old per-handoff path made two reads for each.
func TestListHandoffReturnStatusesBatchesDoneHandoffs(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	doneAt := now.Add(-time.Hour)
	returnedAt := now.Add(-30 * time.Minute)
	repo := &batchedReadsHandoffReturnStub{returns: map[int64]time.Time{1: returnedAt}}
	svc := NewService(nil, Stores{HandoffReturns: repo}, nil, nil, nil, nil, ports.NewFakeClock(now))

	handoffs := []domain.Handoff{
		{ID: 1, State: domain.HandoffStateDone, DoneAt: &doneAt},
		{ID: 2, State: domain.HandoffStateDone, DoneAt: &doneAt},
		{ID: 3, State: domain.HandoffStateLaunch},
	}
	got, err := svc.ListHandoffReturnStatuses(context.Background(), handoffs, 0)
	if err != nil {
		t.Fatalf("ListHandoffReturnStatuses: %v", err)
	}
	if repo.batchCalls != 1 || len(repo.gotIDs) != 2 {
		t.Fatalf("batch reads = %d for ids %v, want 1 read for the 2 done handoffs", repo.batchCalls, repo.gotIDs)
	}
	if st := got[1]; st == nil || st.State != domain.HandoffReturnReturned || st.ReturnedAt == nil || !st.ReturnedAt.Equal(returnedAt) {
		t.Fatalf("handoff 1 status = %+v, want returned at %v", st, returnedAt)
	}
	if st := got[2]; st == nil || st.State == domain.HandoffReturnReturned {
		t.Fatalf("handoff 2 status = %+v, want expected or silent", st)
	}
	if _, ok := got[3]; ok {
		t.Fatalf("handoff 3 is not done, got a status: %+v", got[3])
	}

	repo.batchCalls = 0
	if got, err := svc.ListHandoffReturnStatuses(context.Background(), handoffs[2:], 0); err != nil || len(got) != 0 || repo.batchCalls != 0 {
		t.Fatalf("no done handoff: got %+v, err %v, %d reads, want none", got, err, repo.batchCalls)
	}
}

type batchedReadsInstallationStub struct {
	orchestrationports.InstallationRepository
	installations []domain.Installation
}

func (r *batchedReadsInstallationStub) ListInstallationsByOwner(context.Context, int64) ([]domain.Installation, error) {
	return r.installations, nil
}

type batchedReadsConnectorConfigStub struct {
	choices    map[int64][]domain.InventoryChoice
	batchCalls int
}

func (r *batchedReadsConnectorConfigStub) ListInventoryChoicesByMachines(_ context.Context, ids []int64) (map[int64][]domain.InventoryChoice, error) {
	r.batchCalls++
	return r.choices, nil
}

// The inventory choices of all the owner's machines are read once, not once per machine
// (#1435), and each machine keeps its own decisions.
func TestSpawnableInstallationsByOwnerReadsChoicesOnce(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	installs := &batchedReadsInstallationStub{installations: []domain.Installation{
		{ID: 1, MachineID: 10, Tool: "claude-code"},
		{ID: 2, MachineID: 20, Tool: "claude-code"},
		{ID: 3, MachineID: 30, Tool: "claude-code"},
	}}
	config := &batchedReadsConnectorConfigStub{choices: map[int64][]domain.InventoryChoice{
		20: {{MachineID: 20, Kind: "tool", Key: "claude-code", State: "excluded"}},
	}}
	svc := NewService(nil, Stores{Installations: installs, InventoryChoices: config}, nil, nil, nil, nil, ports.NewFakeClock(now))

	got, err := svc.SpawnableInstallationsByOwner(context.Background(), 7)
	if err != nil {
		t.Fatalf("SpawnableInstallationsByOwner: %v", err)
	}
	if config.batchCalls != 1 {
		t.Fatalf("inventory choices read %d times, want once", config.batchCalls)
	}
	if len(got[10]) != 1 || len(got[30]) != 1 {
		t.Fatalf("machines without decision must stay spawnable: %+v", got)
	}
	if _, ok := got[20]; ok {
		t.Fatalf("machine 20 excluded the tool, still spawnable: %+v", got[20])
	}
}
