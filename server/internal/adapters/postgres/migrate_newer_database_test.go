package postgres_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
)

func TestUnknownMigrationsReportsNewerDatabase(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	got, err := postgres.UnknownMigrations(ctx, pool)
	if err != nil || len(got) != 0 {
		t.Fatalf("same version: %v, %v", got, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ('999999_later.sql')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	got, err = postgres.UnknownMigrations(ctx, pool)
	if err != nil || !reflect.DeepEqual(got, []string{"999999_later.sql"}) {
		t.Fatalf("newer database: %v, %v", got, err)
	}
}
