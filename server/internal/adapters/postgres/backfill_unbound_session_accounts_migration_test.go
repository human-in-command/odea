package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestBackfillUnboundSessionAccountsMigration000070 seeds unbound and
// already-bound sessions before the upgrade, verifies that 000070 binds only
// unambiguous unbound cases (and syncs NULL spawn action targets), leaves
// already-bound, human, and ambiguous rows untouched, and is idempotent on
// rerun.
func TestBackfillUnboundSessionAccountsMigration000070(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000070_")); err != nil {
		t.Fatalf("migrate pre-000070: %v", err)
	}

	var userID, machineID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('bf-owner', 'BF Owner', 'bf-owner@example.test') RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator)
		VALUES ($1, 'bf-box', 'machine', TRUE) RETURNING id
	`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}

	seedAgent := func(name, agentType string) int64 {
		t.Helper()
		var uid any
		if agentType == "human" {
			uid = userID
		}
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO agents (machine_id, name, agent_type, repo, user_id)
			VALUES ($1, $2, $3, 'example/repo', $4) RETURNING id
		`, machineID, name, agentType, uid).Scan(&id); err != nil {
			t.Fatalf("seed agent %s: %v", name, err)
		}
		return id
	}
	opencodeAgentID := seedAgent("bf-opencode", "opencode")
	claudeAgentID := seedAgent("bf-claude", "claude-code")
	geminiAgentID := seedAgent("bf-gemini", "gemini")
	humanAgentID := seedAgent("bf-human", "human")

	seedAccount := func(provider, label, accType, tier, key string) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO tool_accounts (owner_user_id, provider, label, type, billing_tier, key)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id
		`, userID, provider, label, accType, tier, key).Scan(&id); err != nil {
			t.Fatalf("seed account %s/%s: %v", provider, key, err)
		}
		return id
	}
	zenAccID := seedAccount("opencode", "OpenCode Zen", "subscription", "free", "opencode:zen")
	orAcc1ID := seedAccount("openrouter", "OpenRouter 1", "subscription", "free", "openrouter:1")
	orAcc2ID := seedAccount("openrouter", "OpenRouter 2", "subscription", "free", "openrouter:2")
	localAccID := seedAccount("localbox", "Local Box", "local", "local", "localbox:main")
	anthAccID := seedAccount("anthropic", "Claude Max", "subscription", "paid", "anthropic:main")
	googleAccID := seedAccount("google", "Gemini Ultra", "subscription", "paid", "google:main")

	var opencodeInstID, claudeInstID, geminiInstID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO installations (machine_id, tool, version, tool_account_id)
		VALUES ($1, 'opencode', '1.2.0', $2) RETURNING id
	`, machineID, zenAccID).Scan(&opencodeInstID); err != nil {
		t.Fatalf("seed opencode installation: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO installations (machine_id, tool, version, tool_account_id)
		VALUES ($1, 'claude-code', '2.1.0', $2) RETURNING id
	`, machineID, anthAccID).Scan(&claudeInstID); err != nil {
		t.Fatalf("seed claude installation: %v", err)
	}
	// Legacy single-account installation without installation_accounts rows.
	if err := pool.QueryRow(ctx, `
		INSERT INTO installations (machine_id, tool, version, tool_account_id)
		VALUES ($1, 'gemini', '1.0.0', $2) RETURNING id
	`, machineID, googleAccID).Scan(&geminiInstID); err != nil {
		t.Fatalf("seed gemini installation: %v", err)
	}

	bindIA := func(instID, accID int64, models string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `
			INSERT INTO installation_accounts (installation_id, tool_account_id, models)
			VALUES ($1, $2, $3::jsonb)
		`, instID, accID, models); err != nil {
			t.Fatalf("seed installation_account (%d,%d): %v", instID, accID, err)
		}
	}
	bindIA(opencodeInstID, zenAccID, `["opencode/muse-ember-1.1-free"]`)
	bindIA(opencodeInstID, orAcc1ID, `[{"id":"openrouter/unique-free"},{"id":"openrouter/shared-free"}]`)
	bindIA(opencodeInstID, orAcc2ID, `[{"id":"openrouter/shared-free"}]`)
	bindIA(opencodeInstID, localAccID, `["localbox/qwen-35b"]`)
	bindIA(claudeInstID, anthAccID, `["claude-sonnet-5-5"]`)

	seedSession := func(agentID int64, code, adapter string, instID, accID *int64, sessModel, actionParams string) (int64, *int64) {
		t.Helper()
		var actID *int64
		if actionParams != "" {
			var id int64
			if err := pool.QueryRow(ctx, `
				INSERT INTO actions (type, target_installation_id, target_tool_account_id, requester_kind, requester_handle, depth, parameters)
				VALUES ('odea/host.session.spawn', $1, $2, 'operator', 'bf-owner@odea', 1, $3::jsonb) RETURNING id
			`, instID, accID, actionParams).Scan(&id); err != nil {
				t.Fatalf("seed spawn action for %s: %v", code, err)
			}
			actID = &id
		}
		var modelArg any
		if sessModel != "" {
			modelArg = sessModel
		}
		var sid int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO sessions (agent_id, code, adapter, wake_mode, installation_id, tool_account_id, model, spawn_action_id)
			VALUES ($1, $2, $3, 'push', $4, $5, $6, $7) RETURNING id
		`, agentID, code, adapter, instID, accID, modelArg, actID).Scan(&sid); err != nil {
			t.Fatalf("seed session %s: %v", code, err)
		}
		return sid, actID
	}

	// 1. Exact ia.models match on unbound opencode session (no installation_id yet) -> binds orAcc1ID + opencodeInstID.
	sessExact, actExact := seedSession(
		opencodeAgentID, "bf001", "opencode", nil, nil,
		"openrouter/unique-free", fmt.Sprintf(`{"tool":"opencode","model":"openrouter/unique-free","machine_id":%d}`, machineID),
	)
	// 2. Single-account installation without concrete model -> binds anthAccID.
	sessSingleNoModel, _ := seedSession(
		claudeAgentID, "bf002", "claude-code", nil, nil,
		"", "",
	)
	// 3. Legacy single-account installation (only installations.tool_account_id) -> binds googleAccID.
	sessLegacySingle, _ := seedSession(
		geminiAgentID, "bf003", "gemini", nil, nil,
		"gemini-4-neon", "",
	)
	// 4. Historical provider-prefix match (localbox/old-v1) -> binds localAccID.
	sessHistPrefix, _ := seedSession(
		opencodeAgentID, "bf004", "opencode", &opencodeInstID, nil,
		"localbox/old-v1", "",
	)
	// 5. Ambiguous exact model (openrouter/shared-free on 2 accounts) -> stays NULL.
	sessAmbigModel, _ := seedSession(
		opencodeAgentID, "bf005", "opencode", &opencodeInstID, nil,
		"openrouter/shared-free", "",
	)
	// 6. Ambiguous prefix (openrouter/old:free, 2 owner accounts) -> stays NULL.
	sessAmbigPrefix, _ := seedSession(
		opencodeAgentID, "bf006", "opencode", &opencodeInstID, nil,
		"openrouter/old:free", "",
	)
	// 7. Multi-account installation with "auto" / blank model -> stays NULL.
	sessMultiAuto, _ := seedSession(
		opencodeAgentID, "bf007", "opencode", &opencodeInstID, nil,
		"auto", "",
	)
	// 8. Human session -> stays NULL.
	sessHuman, _ := seedSession(
		humanAgentID, "bf008", "human", nil, nil,
		"claude-sonnet-5-5", "",
	)
	// 9. Already-bound session (even if model belongs to another account) -> never overwritten.
	sessAlreadyBound, _ := seedSession(
		opencodeAgentID, "bf009", "opencode", &opencodeInstID, &zenAccID,
		"openrouter/unique-free", "",
	)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000070: %v", err)
	}

	assertBound := func(label string, sessionID int64, actionID *int64, wantAcc *int64) {
		t.Helper()
		var gotAcc *int64
		if err := pool.QueryRow(ctx, `SELECT tool_account_id FROM sessions WHERE id = $1`, sessionID).Scan(&gotAcc); err != nil {
			t.Fatalf("%s: read session %d: %v", label, sessionID, err)
		}
		if wantAcc == nil {
			if gotAcc != nil {
				t.Fatalf("%s: session tool_account_id = %d, want nil", label, *gotAcc)
			}
		} else if gotAcc == nil || *gotAcc != *wantAcc {
			t.Fatalf("%s: session tool_account_id = %v, want %d", label, gotAcc, *wantAcc)
		}
		if actionID != nil && wantAcc != nil {
			var gotAct *int64
			if err := pool.QueryRow(ctx, `SELECT target_tool_account_id FROM actions WHERE id = $1`, *actionID).Scan(&gotAct); err != nil {
				t.Fatalf("%s: read action %d: %v", label, *actionID, err)
			}
			if gotAct == nil || *gotAct != *wantAcc {
				t.Fatalf("%s: action target_tool_account_id = %v, want %d", label, gotAct, *wantAcc)
			}
		}
	}

	checkAll := func(phase string) {
		t.Helper()
		assertBound(phase+" exact ia.models", sessExact, actExact, &orAcc1ID)
		assertBound(phase+" single account no model", sessSingleNoModel, nil, &anthAccID)
		assertBound(phase+" legacy single account", sessLegacySingle, nil, &googleAccID)
		assertBound(phase+" historical prefix", sessHistPrefix, nil, &localAccID)
		assertBound(phase+" ambiguous model", sessAmbigModel, nil, nil)
		assertBound(phase+" ambiguous prefix", sessAmbigPrefix, nil, nil)
		assertBound(phase+" multi-account auto", sessMultiAuto, nil, nil)
		assertBound(phase+" human session", sessHuman, nil, nil)
		assertBound(phase+" already bound untouched", sessAlreadyBound, nil, &zenAccID)
	}
	checkAll("first run")

	// Idempotent rerun: forget 000070 and run MigrateFromFS again.
	if _, err := pool.Exec(ctx, `DELETE FROM schema_migrations WHERE version = '000070_backfill_unbound_session_accounts.sql'`); err != nil {
		t.Fatalf("forget migration 000070: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("rerun 000070: %v", err)
	}
	checkAll("rerun")
}
