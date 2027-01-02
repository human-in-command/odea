package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestSharedSeatWakesMigration000181(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000181_")); err != nil {
		t.Fatalf("migrate pre-000181: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	thread := seed.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Daily', $1, 'personal', $2) RETURNING id`, seed.claude, seed.user)
	woken := seed.id(`INSERT INTO thread_participants (thread_id, agent_id, role, woken_by_all) VALUES ($1, $2, 'creator', TRUE) RETURNING id`, thread, seed.claude)
	quiet := seed.id(`INSERT INTO thread_participants (thread_id, agent_id, role, woken_by_all) VALUES ($1, $2, 'member', FALSE) RETURNING id`, thread, seed.gemini)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000181: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000181_shared_seat_wakes.sql")
	if err != nil {
		t.Fatalf("read 000181: %v", err)
	}
	pgExec(t, ctx, pool, string(body))

	for _, check := range []struct {
		name string
		id   int64
		want bool
	}{
		{"woken participant", woken, true},
		{"quiet participant", quiet, false},
	} {
		var byAll, forSeat bool
		if err := pool.QueryRow(ctx, `SELECT woken_by_all, woken_for_seat FROM thread_participants WHERE id = $1`, check.id).Scan(&byAll, &forSeat); err != nil {
			t.Fatalf("read %s: %v", check.name, err)
		}
		if byAll != check.want || forSeat {
			t.Errorf("%s: woken_by_all = %v (want %v), woken_for_seat = %v (want false)", check.name, byAll, check.want, forSeat)
		}
	}
}
