package postgres

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgconn"

	"odea/server/db/migrations"
)

const singleSourcesMigration = "000114_single_sources.sql"

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// ConsolidateRetiredColumns runs 000114 again for the writers that still fill a
// retired column: the legacy importer and test seeds.
func ConsolidateRetiredColumns(ctx context.Context, q execer) error {
	sql, err := fs.ReadFile(migrations.FS, singleSourcesMigration)
	if err != nil {
		return fmt.Errorf("read %s: %w", singleSourcesMigration, err)
	}
	if _, err := q.Exec(ctx, string(sql)); err != nil {
		return fmt.Errorf("consolidate retired columns: %w", err)
	}
	return nil
}
