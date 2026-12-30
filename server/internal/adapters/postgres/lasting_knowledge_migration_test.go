package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestLastingKnowledgeMigration000132(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000132_")); err != nil {
		t.Fatalf("migrate pre-000132: %v", err)
	}

	var userID, machineID, repoID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('lk-owner', 'LK Owner', 'lk-owner@example.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind, is_operator) VALUES ($1, 'lk-box', 'machine', TRUE) RETURNING id`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version) VALUES ($1, 'example.test/lk', 'lk', 1) RETURNING id`, userID).Scan(&repoID); err != nil {
		t.Fatalf("seed repository: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO repository_sheet_versions (repository_id, version, title, author_kind, author_label) VALUES ($1, 1, 'LK', 'human', 'lk-owner')`, repoID); err != nil {
		t.Fatalf("seed sheet before 000132: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000132: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000132_repository_sheet_lasting_knowledge.sql")
	if err != nil {
		t.Fatalf("read 000132: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000132: %v", err)
	}

	repo := postgres.NewProjectsRepo(pool)
	old, err := repo.GetSheetVersion(ctx, repoID, 1)
	if err != nil || old.LastingKnowledge != "" {
		t.Fatalf("old version = %q, %v; want empty", old.LastingKnowledge, err)
	}

	const text = "Decisions: docs/decisions."
	created, err := repo.CreateSheetVersion(ctx, domain.RepositorySheetVersion{
		RepositoryID: repoID, Version: 2, Title: "LK", Status: "active",
		AuthorKind: "human", AuthorLabel: "lk-owner", LastingKnowledge: text,
		CreatedAt: time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC),
	})
	if err != nil || created.LastingKnowledge != text {
		t.Fatalf("created = %q, %v", created.LastingKnowledge, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE repositories SET current_version = 2 WHERE id = $1`, repoID); err != nil {
		t.Fatalf("set current version: %v", err)
	}
	in, err := postgres.NewSessionRepo(pool).GetWelcomeRepositoryInput(ctx, userID, machineID, &repoID, "", "")
	if err != nil || in == nil || in.LastingKnowledge != text {
		t.Fatalf("welcome input = %+v, %v", in, err)
	}
}
