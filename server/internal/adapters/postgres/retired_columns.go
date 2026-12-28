package postgres

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgconn"

	"odea/server/db/migrations"
)

var singleSourcesMigrations = []string{
	"000114_single_sources.sql",
	"000116_single_source_installation_accounts_and_consent.sql",
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// ConsolidateRetiredColumns runs the single-source migrations again for the
// writers that still fill a retired column: the legacy importer and test seeds.
func ConsolidateRetiredColumns(ctx context.Context, q execer) error {
	for _, name := range singleSourcesMigrations {
		sql, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		if _, err := q.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("consolidate retired columns (%s): %w", name, err)
		}
	}
	return nil
}
