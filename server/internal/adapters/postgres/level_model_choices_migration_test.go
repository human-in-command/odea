package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

// Covers the per-level choices backfill of #838.
func TestLevelModelChoicesMigration000057(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000057_")); err != nil {
		t.Fatalf("migrate pre-000057: %v", err)
	}

	var userID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('choices-owner', 'Choices Owner', 'choices-owner@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	t1 := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	for _, row := range []struct {
		model string
		rank  int
		at    time.Time
	}{
		{"claude-sonnet-5-5", 20, t1},
		{"claude-opus-5", 20, t2},
		{"claude-haiku-5", 30, t1},
		{"claude-haiku-5-old", 0, t1},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO user_level_overrides (owner_user_id, tool, provider, model_id, rank, updated_at)
			VALUES ($1, 'claude-code', 'anthropic', $2, $3, $4)
		`, userID, row.model, row.rank, row.at); err != nil {
			t.Fatalf("seed override %s rank %d: %v", row.model, row.rank, err)
		}
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000057: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000057_level_model_choices.sql")
	if err != nil {
		t.Fatalf("read 000057: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000057: %v", err)
	}

	var oldCount, oldRankZero int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM user_level_overrides WHERE owner_user_id = $1`, userID).Scan(&oldCount); err != nil {
		t.Fatalf("count old overrides: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM user_level_overrides WHERE owner_user_id = $1 AND rank = 0`, userID).Scan(&oldRankZero); err != nil {
		t.Fatalf("count rank 0: %v", err)
	}
	if oldCount != 4 || oldRankZero != 1 {
		t.Fatalf("old table changed: count=%d rank0=%d, want 4 and 1", oldCount, oldRankZero)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO user_level_model_choices (owner_user_id, tool, provider, level_rank, model_id)
		VALUES ($1, 'claude-code', 'anthropic', 15, 'x')
	`, userID); err == nil {
		t.Fatal("level_rank 15 was accepted by the CHECK constraint")
	}

	orch := postgres.NewOrchestrationRepo(pool)
	got, err := orch.ListUserLevelModelChoices(ctx, userID)
	if err != nil {
		t.Fatalf("ListUserLevelModelChoices: %v", err)
	}
	want := []domain.LevelModelChoice{
		{Tool: "claude-code", Provider: "anthropic", LevelRank: 20, ModelID: "claude-opus-5"},
		{Tool: "claude-code", Provider: "anthropic", LevelRank: 30, ModelID: "claude-haiku-5"},
	}
	if len(got) != len(want) {
		t.Fatalf("choices = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("choice[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}

	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	if err := orch.UpsertUserLevelModelChoices(ctx, userID,
		[]domain.LevelModelChoice{{Tool: "claude-code", Provider: "anthropic", LevelRank: 40, ModelID: ""}},
		[]toolaccountsports.LevelChoiceKey{{Tool: "claude-code", Provider: "anthropic", Rank: 30}},
		now); err != nil {
		t.Fatalf("UpsertUserLevelModelChoices: %v", err)
	}
	got, err = orch.ListUserLevelModelChoices(ctx, userID)
	if err != nil {
		t.Fatalf("ListUserLevelModelChoices after upsert: %v", err)
	}
	want = []domain.LevelModelChoice{
		{Tool: "claude-code", Provider: "anthropic", LevelRank: 20, ModelID: "claude-opus-5"},
		{Tool: "claude-code", Provider: "anthropic", LevelRank: 40, ModelID: ""},
	}
	if len(got) != len(want) {
		t.Fatalf("choices after upsert = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("choice[%d] after upsert = %+v, want %+v", i, got[i], want[i])
		}
	}
}
