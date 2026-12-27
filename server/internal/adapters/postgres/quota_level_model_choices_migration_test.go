package postgres_test

import (
	"context"
	"io/fs"
	"slices"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

func TestQuotaLevelModelChoicesMigration000105(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000105_")); err != nil {
		t.Fatalf("migrate pre-000105: %v", err)
	}
	var userID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('quota-owner', 'Quota Owner', 'quota-owner@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO user_level_model_choices (owner_user_id, tool, provider, level_rank, model_id)
		VALUES ($1, 'gemini', 'google', 40, 'claude-opus-5-5')
	`, userID); err != nil {
		t.Fatalf("seed provider-wide choice: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000105: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000105_quota_level_model_choices.sql")
	if err != nil {
		t.Fatalf("read 000105: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000105: %v", err)
	}

	for _, key := range []string{"", "Gemini", " gemini"} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO user_quota_level_model_choices (owner_user_id, tool, provider, quota_key, level_rank, model_id)
			VALUES ($1, 'gemini', 'google', $2, 40, 'x')
		`, userID, key); err == nil {
			t.Fatalf("quota_key %q was accepted", key)
		}
	}

	orch := postgres.NewOrchestrationRepo(pool)
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	wide := domain.LevelModelChoice{Tool: "gemini", Provider: "google", LevelRank: 40, ModelID: "claude-opus-5-5"}
	gemini := domain.LevelModelChoice{Tool: "gemini", Provider: "google", QuotaKey: "gemini", LevelRank: 40, ModelID: "gemini-4-neon-high"}
	restored := domain.LevelModelChoice{Tool: "gemini", Provider: "google", QuotaKey: "claude-gpt", LevelRank: 40, Default: true}
	check := func(step string, want ...domain.LevelModelChoice) {
		t.Helper()
		got, err := orch.ListUserLevelModelChoices(ctx, userID)
		if err != nil {
			t.Fatalf("%s: list: %v", step, err)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: choices = %+v, want %+v", step, got, want)
		}
		data, err := orch.LoadOwnerModelSelectionData(ctx, userID)
		if err != nil {
			t.Fatalf("%s: load model selection: %v", step, err)
		}
		if !slices.Equal(data.LevelChoices, want) {
			t.Fatalf("%s: model selection choices = %+v, want %+v", step, data.LevelChoices, want)
		}
	}
	check("upgraded", wide)

	if err := orch.UpsertUserLevelModelChoices(ctx, userID, []domain.LevelModelChoice{gemini},
		[]orchestrationports.LevelChoiceKey{{Tool: "gemini", Provider: "google", QuotaKey: "claude-gpt", Rank: 40}}, now); err != nil {
		t.Fatalf("write per quota: %v", err)
	}
	check("per quota", wide, restored, gemini)

	if err := orch.UpsertUserLevelModelChoices(ctx, userID, []domain.LevelModelChoice{wide}, nil, now); err != nil {
		t.Fatalf("write provider-wide: %v", err)
	}
	check("provider-wide write", wide)
}
