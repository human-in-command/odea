package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

type liaisonContextTx struct {
	pgx.Tx
	ownerErr error
}

type liaisonContextRow struct{ err error }

func (r liaisonContextRow) Scan(...any) error { return r.err }

func (tx liaisonContextTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "FROM users") {
		return liaisonContextRow{err: tx.ownerErr}
	}
	return liaisonContextRow{}
}

func TestLiaisonLaunchContextReportsAFailedOwnerLookup(t *testing.T) {
	t.Parallel()
	down := errors.New("store down")
	ctx := context.WithValue(context.Background(), txContextKey{}, txState{tx: liaisonContextTx{ownerErr: down}})
	if _, err := (&UIRepo{}).GetLiaisonLaunchContext(ctx, 7, 1, 2); !errors.Is(err, down) {
		t.Fatalf("err = %v, want the owner lookup failure", err)
	}
}
