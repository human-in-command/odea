package session

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

// The session list places each session in its space from the project index. When the index
// cannot be read, every listed session is unreadable under a filter and the answer names
// project_index.
func TestUISessionListNamesAnUnreadProjectIndex(t *testing.T) {
	h := &Handler{deps: Deps{
		Logger: slog.Default(),
		LoadProjectIndex: func(context.Context, int64) (*domain.ProjectIndex, error) {
			return nil, errors.New("db unavailable")
		},
	}}
	rows := []sessionports.UISessionListRow{{ID: 11}, {ID: 12}}
	unread := sessionapp.NewUnreadParts(slog.Default())
	spaces := h.uiSessionSpacesFromSnapshot(context.Background(), 7, rows, unread)
	for _, id := range []int64{11, 12} {
		if !spaces[id].Unreadable {
			t.Fatalf("session %d spaces = %+v, want Unreadable", id, spaces[id])
		}
	}
	if got := unread.List(); !slices.Equal(got, []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex}) {
		t.Fatalf("unread = %v, want [project_index]", got)
	}
}
