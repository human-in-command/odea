package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/shared/apiv3"
)

func TestSingleSourcesMigration000116(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000116_")); err != nil {
		t.Fatalf("migrate pre-000116: %v", err)
	}

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", query, err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec %s: %v", query, err)
		}
	}

	userID := one(`INSERT INTO users (login, display_name, email) VALUES ('owner-lot2', 'Owner Lot 2', 'owner-lot2@example.test') RETURNING id`)
	machineID := one(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'devbox-lot2', 'machine') RETURNING id`, userID)

	accPrimary := one(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key) VALUES ($1, 'anthropic', 'Primary', 'subscription', 'anthropic:lot2-primary') RETURNING id`, userID)
	accSecondary := one(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key) VALUES ($1, 'openai', 'Secondary', 'subscription', 'openai:lot2-secondary') RETURNING id`, userID)
	accLegacy := one(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key) VALUES ($1, 'google', 'Legacy', 'subscription', 'google:lot2-legacy') RETURNING id`, userID)

	instLegacy := one(`INSERT INTO installations (machine_id, tool, version, tool_account_id, capabilities, measured_at)
		VALUES ($1, 'gemini', '1.0.0', $2,
		        '{"models":[{"id":"gemini-4-neon","window":1000000}],"launch_consent":{"kind":"unprompted_actions","state":"required"},"parallel_accounts":false}'::jsonb,
		        $3) RETURNING id`, machineID, accLegacy, now)

	instMulti := one(`INSERT INTO installations (machine_id, tool, version, tool_account_id, capabilities, measured_at)
		VALUES ($1, 'opencode', '1.2.0', $2,
		        '{"models":[{"id":"fallback-model"}],"launch_consent":{"kind":"unprompted_actions","state":"given"},"parallel_accounts":true}'::jsonb,
		        $3) RETURNING id`, machineID, accSecondary, now)
	exec(`INSERT INTO installation_accounts (installation_id, tool_account_id, models, measured_at) VALUES ($1, $2, '["model-primary"]'::jsonb, $3)`, instMulti, accPrimary, now)
	exec(`INSERT INTO installation_accounts (installation_id, tool_account_id, models, measured_at) VALUES ($1, $2, '["model-secondary"]'::jsonb, $3)`, instMulti, accSecondary, now)

	instSingleNullModels := one(`INSERT INTO installations (machine_id, tool, version, tool_account_id, capabilities, measured_at)
		VALUES ($1, 'claude-code', '2.1.0', $2,
		        '{"models":[{"id":"claude-sonnet-5-5","window":200000}],"launch_consent":{"kind":"bogus","state":"maybe"}}'::jsonb,
		        $3) RETURNING id`, machineID, accPrimary, now)
	exec(`INSERT INTO installation_accounts (installation_id, tool_account_id, models, measured_at) VALUES ($1, $2, NULL, $3)`, instSingleNullModels, accPrimary, now)

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate 000116: %v", err)
	}

	var nonNullLegacy int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM installations WHERE tool_account_id IS NOT NULL`).Scan(&nonNullLegacy); err != nil || nonNullLegacy != 0 {
		t.Fatalf("installations with non-null tool_account_id = %d (err=%v), want 0", nonNullLegacy, err)
	}

	var (
		legDefault      bool
		legModels       string
		legConsentKind  *string
		legConsentState *string
		legParallel     *bool
		legCaps         string
	)
	if err := pool.QueryRow(ctx, `
		SELECT ia.is_default, COALESCE(ia.models::text, ''), i.launch_consent_kind, i.launch_consent_state, i.parallel_accounts, COALESCE(i.capabilities::text, '')
		FROM installations i
		JOIN installation_accounts ia ON ia.installation_id = i.id AND ia.tool_account_id = $2
		WHERE i.id = $1
	`, instLegacy, accLegacy).Scan(&legDefault, &legModels, &legConsentKind, &legConsentState, &legParallel, &legCaps); err != nil {
		t.Fatalf("read backfilled instLegacy: %v", err)
	}
	if !legDefault || !strings.Contains(legModels, "gemini-4-neon") {
		t.Errorf("instLegacy account = default=%v models=%q, want true + gemini-4-neon", legDefault, legModels)
	}
	if legConsentKind == nil || *legConsentKind != string(apiv3.LaunchConsentUnpromptedActions) ||
		legConsentState == nil || *legConsentState != string(apiv3.LaunchConsentRequired) {
		t.Errorf("instLegacy consent = (%v, %v), want (unprompted_actions, required)", legConsentKind, legConsentState)
	}
	if legParallel == nil || *legParallel {
		t.Errorf("instLegacy parallel_accounts = %v, want false", legParallel)
	}
	if strings.Contains(legCaps, "launch_consent") {
		t.Errorf("instLegacy capabilities still contains launch_consent: %s", legCaps)
	}

	var multiSecDefault, multiPrimDefault bool
	if err := pool.QueryRow(ctx, `SELECT is_default FROM installation_accounts WHERE installation_id = $1 AND tool_account_id = $2`, instMulti, accSecondary).Scan(&multiSecDefault); err != nil {
		t.Fatalf("read instMulti secondary: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT is_default FROM installation_accounts WHERE installation_id = $1 AND tool_account_id = $2`, instMulti, accPrimary).Scan(&multiPrimDefault); err != nil {
		t.Fatalf("read instMulti primary: %v", err)
	}
	if !multiSecDefault || multiPrimDefault {
		t.Errorf("instMulti defaults: secondary=%v primary=%v, want true/false", multiSecDefault, multiPrimDefault)
	}

	var (
		singleModels string
		singleKind   *string
		singleState  *string
		singlePar    *bool
	)
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(ia.models::text, ''), i.launch_consent_kind, i.launch_consent_state, i.parallel_accounts
		FROM installations i
		JOIN installation_accounts ia ON ia.installation_id = i.id AND ia.tool_account_id = $2
		WHERE i.id = $1
	`, instSingleNullModels, accPrimary).Scan(&singleModels, &singleKind, &singleState, &singlePar); err != nil {
		t.Fatalf("read instSingleNullModels: %v", err)
	}
	if !strings.Contains(singleModels, "claude-sonnet-5-5") {
		t.Errorf("instSingleNullModels models = %q, want claude-sonnet-5-5", singleModels)
	}
	if singleKind != nil || singleState != nil || singlePar != nil {
		t.Errorf("instSingleNullModels typed cols = (%v, %v, %v), want all nil", singleKind, singleState, singlePar)
	}

	uiRepo := postgres.NewUIRepo(pool)
	awaiting, err := uiRepo.ListConsentAwaitingInstallations(ctx, userID)
	if err != nil {
		t.Fatalf("ListConsentAwaitingInstallations: %v", err)
	}
	if len(awaiting) != 1 || awaiting[0].Installation.ID != instLegacy ||
		awaiting[0].Installation.LaunchConsent == nil ||
		awaiting[0].Installation.LaunchConsent.State != apiv3.LaunchConsentRequired {
		t.Fatalf("awaiting consents = %+v, want only instLegacy required", awaiting)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate to the current schema: %v", err)
	}
	orchRepo := postgres.NewOrchestrationRepo(pool)
	insts, err := orchRepo.ListInstallationsByMachine(ctx, machineID)
	if err != nil || len(insts) != 3 {
		t.Fatalf("ListInstallationsByMachine = (%d, %v), want 3", len(insts), err)
	}
	for _, inst := range insts {
		if inst.ID == instMulti {
			if inst.ToolAccountID == nil || *inst.ToolAccountID != accSecondary {
				t.Errorf("instMulti ToolAccountID = %v, want %d", inst.ToolAccountID, accSecondary)
			}
			if len(inst.Accounts) != 2 || inst.Accounts[0].ToolAccountID != accSecondary || !inst.Accounts[0].IsDefault {
				t.Errorf("instMulti Accounts = %+v, want accSecondary first and default", inst.Accounts)
			}
		}
	}

	sessRepo := postgres.NewSessionRepo(pool)
	declared, err := sessRepo.ListInstallationDeclaredModelsRaw(ctx, machineID)
	if err != nil || len(declared) != 3 {
		t.Fatalf("ListInstallationDeclaredModelsRaw = (%d, %v), want 3", len(declared), err)
	}

	if _, err := pool.Exec(ctx, `UPDATE installations SET launch_consent_kind = 'unprompted_actions', launch_consent_state = NULL WHERE id = $1`, instSingleNullModels); err == nil {
		t.Error("partial launch_consent pair accepted")
	}
	if _, err := pool.Exec(ctx, `UPDATE installations SET launch_consent_kind = 'unprompted_actions', launch_consent_state = 'maybe' WHERE id = $1`, instSingleNullModels); err == nil {
		t.Error("invalid launch_consent_state accepted")
	}
	if _, err := pool.Exec(ctx, `UPDATE installation_accounts SET is_default = TRUE WHERE installation_id = $1 AND tool_account_id = $2`, instMulti, accPrimary); err == nil {
		t.Error("duplicate default installation_accounts accepted")
	}

	exec(`DELETE FROM installation_accounts WHERE installation_id = $1 AND tool_account_id = $2`, instLegacy, accLegacy)
	exec(`UPDATE installations SET launch_consent_kind = NULL, launch_consent_state = NULL WHERE id = $1`, instLegacy)
	if err := postgres.ConsolidateRetiredColumns(ctx, pool); err != nil {
		t.Fatalf("ConsolidateRetiredColumns rerun: %v", err)
	}
	var revivedLinks, revivedConsents int
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM installation_accounts WHERE installation_id = $1),
		       (SELECT count(*) FROM installations WHERE id = $1 AND launch_consent_state IS NOT NULL)
	`, instLegacy).Scan(&revivedLinks, &revivedConsents); err != nil || revivedLinks != 0 || revivedConsents != 0 {
		t.Fatalf("revivedLinks=%d revivedConsents=%d err=%v, want 0/0", revivedLinks, revivedConsents, err)
	}

	exec(`DELETE FROM tool_accounts WHERE id = $1`, accLegacy)
}
