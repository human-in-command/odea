package orchestration

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
)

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
