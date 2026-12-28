package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestSchemaHygieneMigration000115 verifies migration 000115 (#2917).
func TestSchemaHygieneMigration000115(t *testing.T) {
	t.Run("clean_upgrade_and_idempotency", func(t *testing.T) {
		pool, _ := startTestPostgres(t)
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000115_")); err != nil {
			t.Fatalf("migrate pre-000115: %v", err)
		}

		var userID, machID, agentID, sessID, threadID, bcID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (login, display_name, email)
			VALUES ('hygiene-owner', 'Hygiene Owner', 'hygiene@example.test')
			RETURNING id
		`).Scan(&userID); err != nil {
			t.Fatalf("seed user: %v", err)
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO machines (owner_user_id, name, kind)
			VALUES ($1, 'hygiene-box', 'machine')
			RETURNING id
		`, userID).Scan(&machID); err != nil {
			t.Fatalf("seed machine: %v", err)
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO agents (machine_id, name, agent_type, repo)
			VALUES ($1, 'hygiene-agent', 'gemini', 'example/repo')
			RETURNING id
		`, machID).Scan(&agentID); err != nil {
			t.Fatalf("seed agent: %v", err)
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO sessions (agent_id, code, adapter, wake_mode, model)
			VALUES ($1, 'hyg01', 'gemini', 'push', 'gemini-4-hydrogen-low')
			RETURNING id
		`, agentID).Scan(&sessID); err != nil {
			t.Fatalf("seed session: %v", err)
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO threads (subject, owner_user_id, created_by, scope)
			VALUES ('Hygiene Thread', $1, $2, 'personal')
			RETURNING id
		`, userID, agentID).Scan(&threadID); err != nil {
			t.Fatalf("seed thread: %v", err)
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO breadcrumbs (to_agent, thread_id, kind, line)
			VALUES ($1, $2, 'signal', 'signal')
			RETURNING id
		`, agentID, threadID).Scan(&bcID); err != nil {
			t.Fatalf("seed breadcrumb: %v", err)
		}

		if _, err := pool.Exec(ctx, `
			INSERT INTO user_level_overrides (owner_user_id, tool, provider, model_id, rank)
			VALUES ($1, 'gemini', 'google', 'gemini-4-hydrogen-low', 10)
		`, userID); err != nil {
			t.Fatalf("seed user_level_overrides: %v", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO user_level_model_choices (owner_user_id, tool, provider, level_rank, model_id)
			VALUES ($1, 'gemini', 'google', 10, 'gemini-4-hydrogen-low')
		`, userID); err != nil {
			t.Fatalf("seed user_level_model_choices: %v", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO user_hidden_newer_models (owner_user_id, tool, provider, level_rank, model_id)
			VALUES ($1, 'gemini', 'google', 10, 'gemini-4-hydrogen-low')
		`, userID); err != nil {
			t.Fatalf("seed user_hidden_newer_models: %v", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO user_quota_level_model_choices (owner_user_id, tool, provider, quota_key, level_rank, model_id)
			VALUES ($1, 'gemini', 'google', 'default', 10, 'gemini-4-hydrogen-low')
		`, userID); err != nil {
			t.Fatalf("seed user_quota_level_model_choices: %v", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, note_signal_bc_id, due_at)
			VALUES ($1, $2, 'handoff_note', 'human', 'hygiene-owner', $3, now() + interval '10 minutes')
		`, sessID, agentID, bcID); err != nil {
			t.Fatalf("seed handoffs: %v", err)
		}

		if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
			t.Fatalf("migrate 000115: %v", err)
		}
		sqlBytes, err := migrations.FS.ReadFile("000115_schema_hygiene.sql")
		if err != nil {
			t.Fatalf("read 000115_schema_hygiene.sql: %v", err)
		}
		if _, err := pool.Exec(ctx, string(sqlBytes)); err != nil {
			t.Fatalf("re-execute 000115 SQL for idempotency: %v", err)
		}

		expectedFKs := []string{
			"fk_user_level_overrides_owner_user",
			"fk_user_level_model_choices_owner_user",
			"fk_user_hidden_newer_models_owner_user",
			"fk_user_quota_level_model_choices_owner_user",
			"fk_handoffs_note_signal_bc",
		}
		for _, name := range expectedFKs {
			var validated bool
			if err := pool.QueryRow(ctx, `
				SELECT convalidated FROM pg_constraint WHERE conname = $1 AND contype = 'f'
			`, name).Scan(&validated); err != nil {
				t.Fatalf("check FK %s: %v", name, err)
			}
			if !validated {
				t.Fatalf("FK %s should be validated on clean DB", name)
			}
		}

		droppedIndexes := []string{
			"ix_repository_sheet_versions_repo",
			"ix_forge_aliases_owner",
			"ix_thread_sheet_visibility_thread",
			"idx_user_level_model_choices_owner",
			"idx_user_level_overrides_owner",
			"ix_repository_sheet_versions_search",
			"ux_thread_steps_in_progress",
		}
		for _, idx := range droppedIndexes {
			var exists bool
			if err := pool.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1)
			`, idx).Scan(&exists); err != nil {
				t.Fatalf("check dropped index %s: %v", idx, err)
			}
			if exists {
				t.Fatalf("index %s should have been dropped", idx)
			}
		}

		keptIndexes := []string{
			"ix_actions_result_session_lineage",
			"ix_actions_target_session_lineage",
			"ix_handoffs_hibernated",
		}
		for _, idx := range keptIndexes {
			var exists bool
			if err := pool.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1)
			`, idx).Scan(&exists); err != nil {
				t.Fatalf("check kept index %s: %v", idx, err)
			}
			if !exists {
				t.Fatalf("index %s must be kept", idx)
			}
		}

		var count int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM handoffs WHERE note_signal_bc_id = $1`, bcID).Scan(&count); err != nil {
			t.Fatalf("count preserved handoffs: %v", err)
		}
		if count != 1 {
			t.Fatalf("expected 1 preserved handoff row, got %d", count)
		}
	})

	t.Run("orphan_preserved_and_fk_kept_not_valid", func(t *testing.T) {
		pool, _ := startTestPostgres(t)
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000115_")); err != nil {
			t.Fatalf("migrate pre-000115: %v", err)
		}

		const orphanUserID int64 = 999999999
		if _, err := pool.Exec(ctx, `
			INSERT INTO user_level_overrides (owner_user_id, tool, provider, model_id, rank)
			VALUES ($1, 'gemini', 'google', 'gemini-4-hydrogen-low', 10)
		`, orphanUserID); err != nil {
			t.Fatalf("seed orphan user_level_overrides: %v", err)
		}

		if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
			t.Fatalf("migrate 000115 with orphan: %v", err)
		}

		var validated bool
		if err := pool.QueryRow(ctx, `
			SELECT convalidated FROM pg_constraint
			WHERE conname = 'fk_user_level_overrides_owner_user' AND contype = 'f'
		`).Scan(&validated); err != nil {
			t.Fatalf("check orphan FK: %v", err)
		}
		if validated {
			t.Fatal("fk_user_level_overrides_owner_user must remain NOT VALID when orphan exists")
		}

		var orphanCount int
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM user_level_overrides WHERE owner_user_id = $1
		`, orphanUserID).Scan(&orphanCount); err != nil {
			t.Fatalf("count orphan rows: %v", err)
		}
		if orphanCount != 1 {
			t.Fatalf("orphan row was deleted (count=%d), must be preserved", orphanCount)
		}
	})
}
