package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// The overview session spaces name the part that could not be read: the project index
// or the session rows, each hidden under a space filter, never passed off as absent.
func TestLoadOverviewSessionSpacesNamesTheFailedPart(t *testing.T) {
	t.Parallel()
	boom := errors.New("db unavailable")
	cases := map[string]struct {
		repo stubUIThreadContextRepo
		want apiv3.UnreadPart
	}{
		"project index":    {repo: stubUIThreadContextRepo{indexErr: boom}, want: apiv3.UnreadPartProjectIndex},
		"session projects": {repo: stubUIThreadContextRepo{overviewRowsErr: boom}, want: apiv3.UnreadPartSessionProjects},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(Stores{ThreadContext: &tc.repo, ProjectIndex: &tc.repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")
			spaces, unread := svc.LoadOverviewSessionSpaces(context.Background(), 7, []int64{1})
			if len(unread) != 1 || unread[0] != tc.want {
				t.Fatalf("unread = %v, want [%s]", unread, tc.want)
			}
			if !spaces[1].Unreadable {
				t.Fatalf("session spaces = %+v, want Unreadable", spaces[1])
			}
		})
	}
}

// A healthy read names nothing.
func TestLoadOverviewSessionSpacesHealthyNamesNothing(t *testing.T) {
	t.Parallel()
	repo := &stubUIThreadContextRepo{overviewRows: []uiports.OverviewSessionExtraRow{{SessionID: 1, MachineOwner: 7}}}
	svc := NewService(Stores{ThreadContext: repo, ProjectIndex: repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")
	_, unread := svc.LoadOverviewSessionSpaces(context.Background(), 7, []int64{1})
	if unread != nil {
		t.Fatalf("unread = %v, want none", unread)
	}
}
