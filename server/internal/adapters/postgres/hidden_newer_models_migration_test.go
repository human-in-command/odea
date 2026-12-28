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

func TestHiddenNewerModelsMigration000079(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000079_")); err != nil {
		t.Fatalf("migrate pre-000079: %v", err)
	}
	var ownerID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('model-chooser', 'Model Chooser', 'model-chooser@example.test') RETURNING id
	`).Scan(&ownerID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO user_level_model_choices (owner_user_id, tool, provider, level_rank, model_id)
		VALUES ($1, 'claude-code', 'anthropic', 40, 'claude-opus-5-6')
	`, ownerID); err != nil {
		t.Fatalf("seed choice: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000079: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000079_hidden_newer_models.sql")
	if err != nil {
		t.Fatalf("read 000079: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000079: %v", err)
	}

	repo := postgres.NewOrchestrationRepo(pool)
	hidden := domain.HiddenNewerModel{Tool: "claude-code", Provider: "anthropic", Rank: 40, Model: "claude-opus-5-7"}
	for range 2 {
		if err := repo.HideNewerModel(ctx, ownerID, hidden, time.Now()); err != nil {
			t.Fatalf("hide: %v", err)
		}
	}
	got, err := repo.ListHiddenNewerModels(ctx, ownerID)
	if err != nil || len(got) != 1 || got[0] != hidden {
		t.Fatalf("hidden = %+v (%v), want %+v once", got, err, hidden)
	}
	choices, err := repo.ListUserLevelModelChoices(ctx, ownerID)
	if err != nil || len(choices) != 1 {
		t.Fatalf("existing choices = %+v (%v), want the seeded one", choices, err)
	}
}
