package machines

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
)

func TestLaunchableToolsFollowsEachOwnersSpawnableTools(t *testing.T) {
	owners := make(map[int64]bool)
	spawnable := func(_ context.Context, owner int64) (map[int64][]domain.Installation, error) {
		owners[owner] = true
		if owner != 1 {
			return map[int64][]domain.Installation{}, nil
		}
		return map[int64][]domain.Installation{7: {{Tool: "claude"}}, 8: {}}, nil
	}
	machines := []machinesports.OverviewMachineRow{{ID: 7, OwnerUserID: 1}, {ID: 8, OwnerUserID: 1}, {ID: 9, OwnerUserID: 2}}
	got := launchableTools(context.Background(), spawnable, nil, machines)
	if len(got[7]) != 1 || got[7][0] != "claude" || len(got[8]) != 0 || len(got[9]) != 0 {
		t.Fatalf("launchableTools() = %v, want only claude on machine 7", got)
	}
	if len(owners) != 2 {
		t.Fatalf("asked %d owners, want 2", len(owners))
	}
}
