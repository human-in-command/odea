package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestRepoColorsFirstAppearanceMigration000090 upgrades a database holding two
// owners: one with an operator-chosen color and several unregistered projects
// (mixed display names, an empty display name resolved through the canonical
// key, and two projects sharing an island key), one with a merged project.
// Every active project without a row gets the least-used slot of the palette,
// the operator-chosen row is untouched, merged projects get nothing, and
// re-executing the SQL directly is idempotent.
func TestRepoColorsFirstAppearanceMigration000090(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000090_")); err != nil {
		t.Fatalf("migrate pre-000090: %v", err)
	}

	var ownerID, otherOwnerID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('color-owner', 'Color Owner', 'color-owner@example.test') RETURNING id
	`).Scan(&ownerID); err != nil {
		t.Fatalf("seed owner: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('other-owner', 'Other Owner', 'other-owner@example.test') RETURNING id
	`).Scan(&otherOwnerID); err != nil {
		t.Fatalf("seed other owner: %v", err)
	}

	seedRepo := func(owner int64, key, display string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `
			INSERT INTO repositories (owner_user_id, canonical_key, display_name, all_spaces)
			VALUES ($1, $2, $3, TRUE)
		`, owner, key, display); err != nil {
			t.Fatalf("seed repository %s: %v", key, err)
		}
	}
	seedRepo(ownerID, "github.com/example/odea", "odea")
	seedRepo(ownerID, "local:mixed", "My_Old Project")
	// A display name with no segment falls back to the canonical key.
	seedRepo(ownerID, "github.com/example/no-display", "/")
	seedRepo(ownerID, "github.com/example/twin", "twin/")
	seedRepo(ownerID, "local:twin-alias", "twin")
	seedRepo(ownerID, "github.com/example/merged", "merged-away")
	if _, err := pool.Exec(ctx, `
		UPDATE repositories SET merged_into_id = (SELECT id FROM repositories WHERE owner_user_id = $1 AND canonical_key = 'github.com/example/odea')
		WHERE owner_user_id = $1 AND canonical_key = 'github.com/example/merged'
	`, ownerID); err != nil {
		t.Fatalf("merge repository: %v", err)
	}
	seedRepo(otherOwnerID, "local:solo", "Solo")

	// The operator already chose a color for one project: slot 0, custom hex.
	if _, err := pool.Exec(ctx, `
		INSERT INTO repo_colors (owner_user_id, repo, slot, color, set_by, set_at)
		VALUES ($1, 'odea', 0, '#112233', 'color-owner', NOW())
	`, ownerID); err != nil {
		t.Fatalf("seed operator color: %v", err)
	}
	// A color left over from a merged-away project occupies slot 1: the
	// catch-up must not count it, or the first new key would skip slot 1.
	if _, err := pool.Exec(ctx, `
		INSERT INTO repo_colors (owner_user_id, repo, slot, set_by, set_at)
		VALUES ($1, 'merged-away', 1, 'color-owner', NOW())
	`, ownerID); err != nil {
		t.Fatalf("seed leftover color: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000090: %v", err)
	}

	colorsOf := func(owner int64) map[string]int {
		t.Helper()
		out := map[string]int{}
		rows, err := pool.Query(ctx, `SELECT repo, slot FROM repo_colors WHERE owner_user_id = $1`, owner)
		if err != nil {
			t.Fatalf("list colors of owner %d: %v", owner, err)
		}
		defer rows.Close()
		for rows.Next() {
			var repo string
			var slot int
			if err := rows.Scan(&repo, &slot); err != nil {
				t.Fatalf("scan color: %v", err)
			}
			out[repo] = slot
		}
		return out
	}

	got := colorsOf(ownerID)
	// The operator-chosen row keeps slot 0 and the leftover color of the
	// merged project stays as is but does not count: the first new key takes
	// slot 1.
	want := map[string]int{"odea": 0, "merged-away": 1, "my-old project": 1, "no-display": 2, "twin": 3}
	if len(got) != len(want) {
		t.Fatalf("owner colors = %v, want exactly %v", got, want)
	}
	for repo, slot := range want {
		if got[repo] != slot {
			t.Fatalf("color of %q = %d, want %d (all: %v)", repo, got[repo], slot, got)
		}
	}
	if other := colorsOf(otherOwnerID); other["solo"] != 0 {
		t.Fatalf("other owner color of solo = %d, want 0", other["solo"])
	}

	// The operator's custom color is untouched.
	var hex *string
	if err := pool.QueryRow(ctx, `SELECT color FROM repo_colors WHERE owner_user_id = $1 AND repo = 'odea'`, ownerID).Scan(&hex); err != nil {
		t.Fatalf("load operator color: %v", err)
	}
	if hex == nil || *hex != "#112233" {
		t.Fatalf("operator color = %v, want #112233", hex)
	}

	countRows := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM repo_colors`).Scan(&n); err != nil {
			t.Fatalf("count repo_colors: %v", err)
		}
		return n
	}
	before := countRows()

	// Execute the migration SQL text directly a second time to verify SQL idempotence.
	rawSQL, err := fs.ReadFile(migrations.FS, "000090_repo_colors_first_appearance.sql")
	if err != nil {
		t.Fatalf("read 000090 sql: %v", err)
	}
	if _, err := pool.Exec(ctx, string(rawSQL)); err != nil {
		t.Fatalf("re-exec 000090 sql: %v", err)
	}
	if after := countRows(); after != before {
		t.Fatalf("migration not idempotent: repo_colors %d->%d", before, after)
	}
}
