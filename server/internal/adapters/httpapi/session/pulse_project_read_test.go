package session

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// A failed read of the pulse's session projects is named, and the sessions are hidden under a
// space filter: the answer never shows more than it could read.
func TestPulseSessionProjectsNamesAFailedRead(t *testing.T) {
	okIndex := func(context.Context, int64) (*domain.ProjectIndex, error) {
		return domain.NewProjectIndex(nil, nil, nil, nil), nil
	}
	rowsOK := func(context.Context, []int64) ([]httpx.SessionProjectRow, error) { return nil, nil }
	failIndex := func(context.Context, int64) (*domain.ProjectIndex, error) {
		return nil, errors.New("db unavailable")
	}
	failRows := func(context.Context, []int64) ([]httpx.SessionProjectRow, error) {
		return nil, errors.New("db unavailable")
	}
	cases := []struct {
		name    string
		index   func(context.Context, int64) (*domain.ProjectIndex, error)
		rows    func(context.Context, []int64) ([]httpx.SessionProjectRow, error)
		wantErr apiv3.UnreadPart
	}{
		{"index", failIndex, rowsOK, apiv3.UnreadPartProjectIndex},
		{"rows", okIndex, failRows, apiv3.UnreadPartSessionProjects},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := &Handler{deps: Deps{
				Logger:                 slog.Default(),
				LoadProjectIndex:       c.index,
				ListSessionProjectRows: c.rows,
			}}
			actor := domain.Actor{UserID: 7}
			unread := sessionapp.NewUnreadParts(slog.Default())
			spaces, _, _ := h.loadPulseSessionProjects(context.Background(), actor, []int64{11}, unread)
			if got := unread.List(); len(got) != 1 || got[0] != c.wantErr {
				t.Fatalf("unread = %v, want [%s]", got, c.wantErr)
			}
			if !spaces[11].Unreadable {
				t.Fatalf("spaces = %+v, want Unreadable", spaces[11])
			}
		})
	}
}
