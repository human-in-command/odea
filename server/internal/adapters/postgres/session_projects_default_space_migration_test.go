package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestSessionProjectsDefaultSpaceMigration000066 upgrades a database holding
// an unspaced project, an all_spaces project, an explicitly spaced project,
// and an owner whose default space has a non-default key: only unspaced
// projects are moved to their owner's default space, no second default space is
// created, and re-executing the SQL directly is idempotent.
func TestSessionProjectsDefaultSpaceMigration000066(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000066_")); err != nil {
		t.Fatalf("migrate pre-000066: %v", err)
	}

	var userID, customOwnerID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('space-owner', 'Space Owner', 'space-owner@example.test') RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('custom-default-owner', 'Custom Default', 'custom-default@example.test') RETURNING id
	`).Scan(&customOwnerID); err != nil {
		t.Fatalf("seed customOwner: %v", err)
	}

	var workSpaceID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO spaces (owner_user_id, key, label, is_default)
		VALUES ($1, 'work', 'Work', FALSE) RETURNING id
	`, userID).Scan(&workSpaceID); err != nil {
		t.Fatalf("seed work space: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO spaces (owner_user_id, key, label, is_default)
		VALUES ($1, 'home', 'Home', TRUE)
	`, customOwnerID); err != nil {
		t.Fatalf("seed custom default space: %v", err)
	}

	var unspacedID, allSpacesID, explicitID, customUnspacedID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO repositories (owner_user_id, canonical_key, display_name, all_spaces)
		VALUES ($1, 'local:unspaced', 'Unspaced', FALSE) RETURNING id
	`, userID).Scan(&unspacedID); err != nil {
		t.Fatalf("seed unspaced repo: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO repositories (owner_user_id, canonical_key, display_name, all_spaces)
		VALUES ($1, 'local:all', 'All', TRUE) RETURNING id
	`, userID).Scan(&allSpacesID); err != nil {
		t.Fatalf("seed all_spaces repo: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO repositories (owner_user_id, canonical_key, display_name, all_spaces)
		VALUES ($1, 'local:work', 'Work', FALSE) RETURNING id
	`, userID).Scan(&explicitID); err != nil {
		t.Fatalf("seed explicit repo: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO repository_spaces (repository_id, space_id) VALUES ($1, $2)
	`, explicitID, workSpaceID); err != nil {
		t.Fatalf("seed explicit repo space: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO repositories (owner_user_id, canonical_key, display_name, all_spaces)
		VALUES ($1, 'local:custom-unspaced', 'Custom Unspaced', FALSE) RETURNING id
	`, customOwnerID).Scan(&customUnspacedID); err != nil {
		t.Fatalf("seed custom unspaced repo: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000066: %v", err)
	}

	countRows := func() (spacesCnt, repoSpacesCnt int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM spaces`).Scan(&spacesCnt); err != nil {
			t.Fatalf("count spaces: %v", err)
		}
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM repository_spaces`).Scan(&repoSpacesCnt); err != nil {
			t.Fatalf("count repository_spaces: %v", err)
		}
		return spacesCnt, repoSpacesCnt
	}
	spacesBefore, repoSpacesBefore := countRows()

	// Execute the migration SQL text directly a second time to verify SQL idempotence.
	rawSQL, err := fs.ReadFile(migrations.FS, "000066_session_projects_default_space.sql")
	if err != nil {
		t.Fatalf("read 000066 sql: %v", err)
	}
	if _, err := pool.Exec(ctx, string(rawSQL)); err != nil {
		t.Fatalf("re-exec 000066 sql: %v", err)
	}
	spacesAfter, repoSpacesAfter := countRows()
	if spacesAfter != spacesBefore || repoSpacesAfter != repoSpacesBefore {
		t.Fatalf("migration not idempotent: spaces %d->%d, repository_spaces %d->%d",
			spacesBefore, spacesAfter, repoSpacesBefore, repoSpacesAfter)
	}

	spacesOf := func(repoID int64) []string {
		t.Helper()
		var keys []string
		if err := pool.QueryRow(ctx, `
			SELECT ARRAY(
				SELECT s.key FROM repository_spaces rs
				JOIN spaces s ON s.id = rs.space_id
				WHERE rs.repository_id = $1
				ORDER BY s.key
			)
		`, repoID).Scan(&keys); err != nil {
			t.Fatalf("query spaces for repo %d: %v", repoID, err)
		}
		return keys
	}

	if got := spacesOf(unspacedID); len(got) != 1 || got[0] != "default" {
		t.Fatalf("unspaced repo spaces = %v, want [default]", got)
	}
	if got := spacesOf(allSpacesID); len(got) != 0 {
		t.Fatalf("all_spaces repo spaces = %v, want []", got)
	}
	if got := spacesOf(explicitID); len(got) != 1 || got[0] != "work" {
		t.Fatalf("explicit repo spaces = %v, want [work]", got)
	}
	if got := spacesOf(customUnspacedID); len(got) != 1 || got[0] != "home" {
		t.Fatalf("custom owner unspaced repo spaces = %v, want [home]", got)
	}

	var customDefaultCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM spaces WHERE owner_user_id = $1 AND is_default`, customOwnerID).Scan(&customDefaultCount); err != nil {
		t.Fatalf("count customOwner default spaces: %v", err)
	}
	if customDefaultCount != 1 {
		t.Fatalf("customOwner default spaces = %d, want 1", customDefaultCount)
	}
}
