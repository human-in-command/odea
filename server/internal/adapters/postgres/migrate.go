package postgres

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/db/migrations"
)

const createSchemaMigrationsTableSQL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version    TEXT PRIMARY KEY,
	applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`

// Migrate applies all embedded SQL migration files from server/db/migrations/
// in lexicographical order. Already-applied files tracked in schema_migrations
// are skipped, making Migrate safe to call repeatedly.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	return MigrateFromFS(ctx, pool, migrations.FS)
}

// MigrateFromFS applies all top-level *.sql files from fsys in lexicographical
// order, recording each version in schema_migrations inside the same
// transaction.
func MigrateFromFS(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	if pool == nil {
		return fmt.Errorf("postgres: migrate requires non-nil pool")
	}
	if fsys == nil {
		return fmt.Errorf("postgres: migrate requires non-nil filesystem")
	}

	if _, err := pool.Exec(ctx, createSchemaMigrationsTableSQL); err != nil {
		return fmt.Errorf("postgres: ensure schema_migrations table: %w", err)
	}

	files, err := migrationFiles(fsys)
	if err != nil {
		return err
	}

	for _, name := range files {
		var alreadyApplied bool
		err := pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`,
			name,
		).Scan(&alreadyApplied)
		if err != nil {
			return fmt.Errorf("postgres: check migration %s: %w", name, err)
		}
		if alreadyApplied {
			continue
		}

		sqlBytes, err := fs.ReadFile(fsys, name)
		if err != nil {
			return fmt.Errorf("postgres: read migration %s: %w", name, err)
		}

		tx, err := pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("postgres: begin migration %s: %w", name, err)
		}

		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback(ctx) // best-effort rollback on failed migration
			return fmt.Errorf("postgres: execute migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1)`,
			name,
		); err != nil {
			_ = tx.Rollback(ctx) // best-effort rollback on failed migration
			return fmt.Errorf("postgres: record migration %s: %w", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("postgres: commit migration %s: %w", name, err)
		}
	}

	return nil
}

// migrationFiles lists the top-level *.sql files of fsys in lexicographical order.
func migrationFiles(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("postgres: read migrations dir: %w", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	return files, nil
}

// UnknownMigrations names the migrations recorded in the database that this
// server does not carry: a newer version ran on it. Migrations only add, so the
// server still works.
func UnknownMigrations(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	carried, err := migrationFiles(migrations.FS)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("postgres: read schema_migrations: %w", err)
	}
	recorded, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("postgres: read schema_migrations: %w", err)
	}
	return unknownVersions(recorded, carried), nil
}

// unknownVersions returns, sorted, the recorded versions absent from carried.
func unknownVersions(recorded, carried []string) []string {
	var out []string
	for _, v := range recorded {
		if !slices.Contains(carried, v) {
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}
