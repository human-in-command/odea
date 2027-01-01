package machines

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

func TestLaunchableMachinesFollowsEachOwnersSpawnableTools(t *testing.T) {
	owners := make(map[int64]bool)
	spawnable := func(_ context.Context, owner int64) (map[int64][]domain.Installation, error) {
		owners[owner] = true
		if owner != 1 {
			return map[int64][]domain.Installation{}, nil
		}
		return map[int64][]domain.Installation{7: {{Tool: "claude"}}, 8: {}}, nil
	}
	machines := []machinesports.OverviewMachineRow{{ID: 7, OwnerUserID: 1}, {ID: 8, OwnerUserID: 1}, {ID: 9, OwnerUserID: 2}}
	got := launchableMachines(context.Background(), spawnable, nil, machines)
	if !got[7] || got[8] || got[9] {
		t.Fatalf("launchableMachines() = %v, want only machine 7", got)
	}
	if len(owners) != 2 {
		t.Fatalf("asked %d owners, want 2", len(owners))
	}
}
