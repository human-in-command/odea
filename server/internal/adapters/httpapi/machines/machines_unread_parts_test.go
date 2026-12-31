package machines

import (
	"context"
	"errors"
	machinesapp "odea/server/internal/app/machines"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestMachineRepoVisibleNamesAnUnreadProjectIndex(t *testing.T) {
	h := &Handler{deps: Deps{
		LoadProjectIndex: func(context.Context, int64) (*domain.ProjectIndex, error) {
			return nil, errors.New("db unavailable")
		},
	}}
	var machIdx *domain.ProjectIndex
	unread := machinesapp.NewUnreadParts(nil)
	acc := &overviewRepoAccum{path: "/home/u/repo", name: "repo"}
	if h.isMachineRepoVisibleInContext(context.Background(), 7, 1, "work", acc, &machIdx, unread) {
		t.Fatal("a repository is shown under the work filter despite the unreadable index")
	}
	if got := unread.List(); len(got) != 1 || got[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", got)
	}
}

func TestMachineSessionsSpaceFilterNamesAFailedRead(t *testing.T) {
	h := &Handler{deps: Deps{
		LoadSessionSpaces: func(context.Context, int64, []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
			return map[int64]domain.SpaceSet{11: {Unreadable: true}}, []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex}
		},
	}}
	machinesOut := []machineOverviewJSON{{Sessions: []apiv3.MachineSessionItem{{SessionID: 11}}}}
	unread := h.applyMachineSessionsSpaceFilter(context.Background(), 7, "work", machinesOut, []int64{11})
	if len(unread) != 1 || unread[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", unread)
	}
	if kept := machinesOut[0].Sessions; len(kept) != 0 {
		t.Fatalf("an unreadable session stays under the work filter: %+v", kept)
	}
}
