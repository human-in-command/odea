package machines

import (
	"context"
	"errors"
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
	got, failed := launchableTools(context.Background(), spawnable, nil, machines)
	if len(got[7]) != 1 || got[7][0] != "claude" || len(got[8]) != 0 || len(got[9]) != 0 {
		t.Fatalf("launchableTools() = %v, want only claude on machine 7", got)
	}
	if len(failed) != 0 {
		t.Fatalf("failed = %v, want none", failed)
	}
	if len(owners) != 2 {
		t.Fatalf("asked %d owners, want 2", len(owners))
	}
}

func TestLaunchableToolsNamesTheMachinesWhoseSpawnableReadFailed(t *testing.T) {
	spawnable := func(_ context.Context, owner int64) (map[int64][]domain.Installation, error) {
		if owner != 1 {
			return nil, errors.New("db unavailable")
		}
		return map[int64][]domain.Installation{7: {{Tool: "claude"}}}, nil
	}
	machines := []machinesports.OverviewMachineRow{{ID: 7, OwnerUserID: 1}, {ID: 8, OwnerUserID: 1}, {ID: 9, OwnerUserID: 2}}
	got, failed := launchableTools(context.Background(), spawnable, nil, machines)
	if len(got[7]) != 1 || got[7][0] != "claude" {
		t.Fatalf("launchableTools() = %v, want claude on machine 7", got)
	}
	if _, ok := failed[9]; !ok {
		t.Fatalf("failed = %v, want machine 9 (its owner could not be read)", failed)
	}
	if _, ok := failed[7]; ok {
		t.Fatalf("failed = %v, machine 7 was read", failed)
	}
}
