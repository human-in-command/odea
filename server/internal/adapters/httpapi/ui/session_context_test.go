package ui

import (
	"context"
	"errors"
	"odea/shared/apiv3"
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
	err   error
	rows  []uiports.SessionProjectRow
}

func (s *projectIndexUIRepo) LoadProjectIndex(context.Context, int64) (*domain.ProjectIndex, error) {
	return s.index, s.err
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

	got, gotUnread := h.LoadSessionSpaces(context.Background(), 7, []int64{1, 2})
	if gotUnread != nil {
		t.Fatalf("unread = %v, want none", gotUnread)
	}
	if set, ok := got[1]; !ok || len(set.Keys) != 1 || set.Keys[0] != "work" {
		t.Fatalf("own linked session spaces = %+v (present %v), want [work]", set, ok)
	}
	if _, ok := got[2]; ok {
		t.Fatalf("foreign unlinked session classified: %+v", got[2])
	}

	if out, _ := (&Handler{}).LoadSessionSpaces(context.Background(), 7, []int64{1}); len(out) != 0 {
		t.Fatalf("without a UI service spaces = %+v, want none", out)
	}
}

// An unreadable project index marks every requested session unreadable: a space filter hides
// it, the unfiltered list keeps it.
func TestLoadSessionSpacesMarksUnreadableWhenIndexFails(t *testing.T) {
	repo := &projectIndexUIRepo{
		err:  errors.New("db unavailable"),
		rows: []uiports.SessionProjectRow{{SessionID: 1, MachineOwner: 7}},
	}
	h := NewHandler(Deps{UI: uiapp.NewService(uiapp.Stores{ProjectIndex: repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")})

	got, gotUnread := h.LoadSessionSpaces(context.Background(), 7, []int64{1, 2})
	if len(gotUnread) != 1 || gotUnread[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", gotUnread)
	}
	for _, id := range []int64{1, 2} {
		set, ok := got[id]
		if !ok || !set.Unreadable {
			t.Fatalf("session %d spaces = %+v (present %v), want unreadable", id, set, ok)
		}
		if domain.SpaceSetVisible(set, "work") {
			t.Fatalf("session %d shown under the work filter despite the unreadable index", id)
		}
		if !domain.SpaceSetVisible(set, domain.SpaceKeyAll) {
			t.Fatalf("session %d hidden in the unfiltered list", id)
		}
	}
}
