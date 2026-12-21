package ui

import (
	"context"
	"testing"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type projectIndexUIRepo struct {
	uiports.UIProjectIndexRepository
	index *domain.ProjectIndex
	rows  []uiports.SessionProjectRow
}

func (s *projectIndexUIRepo) LoadProjectIndex(context.Context, int64) *domain.ProjectIndex {
	return s.index
}
func (s *projectIndexUIRepo) ListSessionProjectRows(context.Context, []int64) ([]uiports.SessionProjectRow, error) {
	return s.rows, nil
}

func TestLoadSessionSpacesResolvesOwnAndForeignSessions(t *testing.T) {
	repoID := int64(11)
	repo := &projectIndexUIRepo{
		index: domain.NewProjectIndex([]domain.ProjectIndexRepo{{ID: repoID, CanonicalKey: "k", Spaces: []string{"work"}}}, nil, nil, nil),
		rows: []uiports.SessionProjectRow{
			// Own machine: the linked repository resolves to the project's spaces.
			{SessionID: 1, Input: domain.SessionProjectInput{RepositoryID: &repoID}, MachineOwner: 7},
			// Foreign machine, no link: nothing is inferred from its working copy.
			{SessionID: 2, Input: domain.SessionProjectInput{CWD: "/somewhere"}, MachineOwner: 8},
		},
	}
	h := NewHandler(Deps{UI: uiapp.NewService(uiapp.Stores{ProjectIndex: repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")})

	got := h.LoadSessionSpaces(context.Background(), 7, []int64{1, 2})
	if set, ok := got[1]; !ok || len(set.Keys) != 1 || set.Keys[0] != "work" {
		t.Fatalf("own linked session spaces = %+v (present %v), want [work]", set, ok)
	}
	if _, ok := got[2]; ok {
		t.Fatalf("foreign unlinked session classified: %+v", got[2])
	}

	if out := (&Handler{}).LoadSessionSpaces(context.Background(), 7, []int64{1}); len(out) != 0 {
		t.Fatalf("without a UI service spaces = %+v, want none", out)
	}
}
