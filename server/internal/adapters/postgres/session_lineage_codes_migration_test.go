package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestLineageCodesMigration000156(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000156_")); err != nil {
		t.Fatalf("migrate pre-000156: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	first := seed.session(seed.claude, "", nil)
	second := seed.session(seed.claude, "", &first)
	seed.handoff(first, second, "done")
	alone := seed.session(seed.gemini, "", nil)

	codes := func(query string) string {
		t.Helper()
		var out string
		if err := pool.QueryRow(ctx, query).Scan(&out); err != nil {
			t.Fatalf("read codes: %v", err)
		}
		return out
	}
	const sessionCodes = `SELECT string_agg(code, ',' ORDER BY id) FROM sessions`
	const lineageCodes = `SELECT string_agg(COALESCE(code, '-'), ',' ORDER BY current_session_id) FROM session_lineages`
	before := codes(sessionCodes)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000156: %v", err)
	}
	if after := codes(sessionCodes); after != before {
		t.Fatalf("session codes rewritten: %s, then %s", before, after)
	}
	lineages := codes(lineageCodes)
	var want string
	if err := pool.QueryRow(ctx, `SELECT string_agg(code, ',' ORDER BY id) FROM sessions WHERE id IN ($1, $2)`, second, alone).Scan(&want); err != nil || lineages != want {
		t.Fatalf("lineage codes = %s (%v), want the codes of the current relays %s", lineages, err, want)
	}

	body, err := fs.ReadFile(migrations.FS, "000156_lineage_codes.sql")
	if err != nil {
		t.Fatalf("read 000156: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET code = (SELECT code FROM sessions WHERE id = $2) WHERE id = $1`, first, second); err != nil {
		t.Fatalf("share a code: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("replay 000156: %v", err)
	}
	if again := codes(lineageCodes); again != lineages {
		t.Fatalf("a replay changed the lineage codes: %s, then %s", lineages, again)
	}
}
