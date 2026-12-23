package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// failingQuerier fails every read: a project index whose first read fails must say so.
type failingQuerier struct{ err error }

func (q failingQuerier) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (q failingQuerier) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, q.err
}

func (q failingQuerier) QueryRow(context.Context, string, ...any) pgx.Row {
	return liaisonContextRow{err: q.err}
}

func TestLoadProjectIndexReturnsAFailedRead(t *testing.T) {
	t.Parallel()
	down := errors.New("store down")
	idxs, responders, err := loadProjectIndexesByOwnersChecked(context.Background(), failingQuerier{err: down}, []int64{7})
	if !errors.Is(err, down) {
		t.Fatalf("err = %v, want the repository read failure", err)
	}
	if idxs[7] == nil {
		t.Fatal("a failed read keeps an empty index for the owner, never a missing one")
	}
	if len(responders) != 0 {
		t.Fatalf("responders = %v, want none from a failed read", responders)
	}
}
