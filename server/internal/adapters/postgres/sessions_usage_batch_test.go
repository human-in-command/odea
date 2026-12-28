package postgres_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/server/internal/testpg"
)

// TestUsageWindowBundleMatchesLegacyAndBoundsQueries verifies that the
// consolidated LoadUsageWindowBundle query returns the exact same sessions,
// samples, and cache minutes as the three separate legacy queries while
// bounding PostgreSQL round-trips to a single query and preserving NULL
// spawn_action_id rows.
func TestUsageWindowBundleMatchesLegacyAndBoundsQueries(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	since := now.Add(-24 * time.Hour)
	until := now.Truncate(time.Minute).Add(time.Minute)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	userID := one(`INSERT INTO users (login, display_name, email, state) VALUES ('ub-owner', 'UB Owner', 'ub@example.test', 'active') RETURNING id`)
	machID := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('ub-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
	agentID := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'ub-agent', 'claude-code', 'repo-ub', $2, $2) RETURNING id`, machID, now)
	accID := one(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier) VALUES ($1, 'anthropic', 'Claude', 'subscription', 'ub-k1', 'paid') RETURNING id`, userID)

	sessGolden := one(`
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, tool_account_id, model, reasoning, started_at, last_seen_at)
		VALUES ($1, 'ub001', 'claude-code', 'push', $2, 'claude-sonnet-5-5', 'medium', $3, $3) RETURNING id
	`, agentID, accID, since.Add(-4*time.Hour))
	actGolden := one(`
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, result, result_session_id, requested_at)
		VALUES ('odea/host.session.spawn', $1, 'operator', 'coord@ub-box', 1, 'done', '{"level":"advanced"}'::jsonb, $2::jsonb, $1, $3) RETURNING id
	`, sessGolden, fmt.Sprintf(`{"session_id":%d}`, sessGolden), since.Add(-4*time.Hour))
	if _, err := pool.Exec(ctx, `UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, sessGolden, actGolden); err != nil {
		t.Fatalf("link spawn_action_id: %v", err)
	}

	// Legacy session with spawn_action_id IS NULL and only target_session_id action.
	sessNull := one(`
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, tool_account_id, model, started_at, last_seen_at)
		VALUES ($1, 'ub002', 'claude-code', 'push', $2, 'claude-sonnet-5-5', $3, $3) RETURNING id
	`, agentID, accID, since.Add(-2*time.Hour))
	_ = one(`
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ('odea/host.session.spawn', $1, 'operator', 'legacy@ub-box', 1, 'done', '{"level":"basic"}'::jsonb, $2) RETURNING id
	`, sessNull, since.Add(-2*time.Hour))

	// Cold-reload lookback minute before since + in-window minutes.
	for _, m := range []struct {
		sid int64
		at  time.Time
		in  int64
	}{
		{sessGolden, since.Add(-30 * time.Minute), 1000},
		{sessGolden, since.Add(15 * time.Minute), 2000},
		{sessNull, since.Add(30 * time.Minute), 500},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO activity_minutes (session_id, minute, working_seconds, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, requests)
			VALUES ($1, $2, 60, $3, 100, 10000, 500, 2)
		`, m.sid, m.at, m.in); err != nil {
			t.Fatalf("seed minute: %v", err)
		}
	}

	repo := postgres.NewSessionRepo(pool)
	win := domain.ParseUsageWindow("24h")
	stepSec := win.Step.Seconds()
	maxBar := int64(win.Bars() - 1)

	legacyCtx, legacyCounter := dbtrace.WithCounter(ctx)
	legacySessions, err := repo.ListUsageSessions(legacyCtx, userID, since, until)
	if err != nil {
		t.Fatalf("ListUsageSessions: %v", err)
	}
	sids := []int64{sessGolden, sessNull}
	legacySamples, err := repo.ListUsageMinuteSamples(legacyCtx, sids, since, until, stepSec, maxBar)
	if err != nil {
		t.Fatalf("ListUsageMinuteSamples: %v", err)
	}
	legacyCache, err := repo.ListUsageCacheMinutes(legacyCtx, sids, since, until)
	if err != nil {
		t.Fatalf("ListUsageCacheMinutes: %v", err)
	}
	legacyQueries := legacyCounter.Count()

	bundleCtx, bundleCounter := dbtrace.WithCounter(ctx)
	bundle, err := repo.LoadUsageWindowBundle(bundleCtx, userID, since, until, stepSec, maxBar, true)
	if err != nil {
		t.Fatalf("LoadUsageWindowBundle: %v", err)
	}
	bundleQueries := bundleCounter.Count()

	if bundleQueries != 1 {
		t.Fatalf("LoadUsageWindowBundle issued %d queries, want 1", bundleQueries)
	}
	if bundleQueries >= legacyQueries {
		t.Fatalf("bundle saved nothing: %d bundle vs %d legacy queries", bundleQueries, legacyQueries)
	}
	if len(bundle.Sessions) != len(legacySessions) || len(bundle.Sessions) != 2 {
		t.Fatalf("sessions len = %d, want %d (NULL spawn_action_id row must remain)", len(bundle.Sessions), len(legacySessions))
	}
	if !reflect.DeepEqual(bundle.Samples, legacySamples) {
		t.Fatalf("samples differ\n bundle: %+v\n legacy: %+v", bundle.Samples, legacySamples)
	}
	if !reflect.DeepEqual(bundle.CacheMinutes, legacyCache) {
		t.Fatalf("cache minutes differ\n bundle: %+v\n legacy: %+v", bundle.CacheMinutes, legacyCache)
	}

	// Verify ListSessionSpawnActions finds the NULL fallback session without scanning JSONB.
	fbCtx, fbCounter := dbtrace.WithCounter(ctx)
	fbRows, err := repo.ListSessionSpawnActions(fbCtx, []int64{sessNull})
	if err != nil {
		t.Fatalf("ListSessionSpawnActions fallback: %v", err)
	}
	if fbCounter.Count() != 1 || len(fbRows) != 1 || fbRows[0].SessionID != sessNull {
		t.Fatalf("unexpected fallback spawn rows (%d queries): %+v", fbCounter.Count(), fbRows)
	}

	// Verify LoadOwnerUsageAccountsAndSummary matches the two legacy queries in one query.
	legSubCtx, legSubCounter := dbtrace.WithCounter(ctx)
	legAccs, err := repo.ListOwnerUsageAccounts(legSubCtx, userID, now)
	if err != nil {
		t.Fatalf("ListOwnerUsageAccounts: %v", err)
	}
	legSum, err := repo.ListOwnerAccountUsageSummary(legSubCtx, userID, now)
	if err != nil {
		t.Fatalf("ListOwnerAccountUsageSummary: %v", err)
	}

	batSubCtx, batSubCounter := dbtrace.WithCounter(ctx)
	batSub, err := repo.LoadOwnerUsageAccountsAndSummary(batSubCtx, userID, now)
	if err != nil {
		t.Fatalf("LoadOwnerUsageAccountsAndSummary: %v", err)
	}
	if batSubCounter.Count() != 1 || batSubCounter.Count() >= legSubCounter.Count() {
		t.Fatalf("accounts+summary queries = %d, legacy = %d", batSubCounter.Count(), legSubCounter.Count())
	}
	if !reflect.DeepEqual(batSub.Accounts, legAccs) {
		t.Fatalf("accounts differ\n batched: %+v\n legacy:  %+v", batSub.Accounts, legAccs)
	}
	if !reflect.DeepEqual(batSub.Summary, legSum) {
		t.Fatalf("summary differs\n batched: %+v\n legacy:  %+v", batSub.Summary, legSum)
	}
}

// TestUISessionsAndCreditStateBoundsQueriesAndKeepsNullSpawn checks that the
// batched UI sessions queries and consolidated credit/suspension query preserve
// NULL spawn_action_id rows, match GetDeliverySessionStates, and stay within a
// strict dbtrace query ceiling.
func TestUISessionsAndCreditStateBoundsQueriesAndKeepsNullSpawn(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Now().UTC().Truncate(time.Second)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	userID := one(`INSERT INTO users (login, display_name, email, state) VALUES ('ui-owner', 'UI Owner', 'ui@example.test', 'active') RETURNING id`)
	machID := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('ui-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
	agentID := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'ui-agent', 'claude-code', 'repo-ui', $2, $2) RETURNING id`, machID, now)
	accID := one(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier) VALUES ($1, 'anthropic', 'Claude', 'subscription', 'ui-k1', 'paid') RETURNING id`, userID)
	instID := one(`INSERT INTO installations (machine_id, tool, version, capabilities) VALUES ($1, 'claude-code', '2.1.0', '{"present":{"odea/session.effort.set":{"via":"cli"}},"models":[{"id":"claude-sonnet-5-5","window":200000}]}'::jsonb) RETURNING id`, machID)
	if _, err := pool.Exec(ctx, `INSERT INTO installation_accounts (installation_id, tool_account_id, is_default, models) VALUES ($1, $2, TRUE, '[{"id":"claude-sonnet-5-5","window":200000}]'::jsonb)`, instID, accID); err != nil {
		t.Fatalf("seed installation_account: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO quotas (tool_account_id, scope, window_name, utilization, resets_at, measured_at, source, reliability) VALUES ($1, '', '5h', 100, $2, $3, 'test', 'official')`, accID, now.Add(time.Hour), now); err != nil {
		t.Fatalf("seed quota: %v", err)
	}

	sessGold := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, installation_id, tool_account_id, model, started_at, last_seen_at) VALUES ($1, 'ui001', 'claude-code', 'push', $2, $3, 'claude-sonnet-5-5', $4, $4) RETURNING id`, agentID, instID, accID, now)
	actGold := one(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at, finished_at) VALUES ('odea/host.session.spawn', $1, 'operator', 'coord@ui-box', 1, 'done', '{"level":"expert"}'::jsonb, $2, $2) RETURNING id`, sessGold, now)
	if _, err := pool.Exec(ctx, `UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, sessGold, actGold); err != nil {
		t.Fatalf("link spawn_action_id: %v", err)
	}
	sessNull := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, installation_id, tool_account_id, model, started_at, last_seen_at) VALUES ($1, 'ui002', 'claude-code', 'push', $2, $3, 'claude-sonnet-5-5', $4, $4) RETURNING id`, agentID, instID, accID, now)
	_ = one(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at, finished_at) VALUES ('odea/host.session.spawn', $1, 'operator', 'legacy@ui-box', 1, 'done', '{"level":"basic"}'::jsonb, $2, $2) RETURNING id`, sessNull, now)

	sessRepo := postgres.NewSessionRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)

	// Measure the consolidated UI sessions repository reads.
	c, counter := dbtrace.WithCounter(ctx)
	rows, err := sessRepo.ListUISessions(c, userID)
	if err != nil {
		t.Fatalf("ListUISessions: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("ListUISessions len = %d, want 2 (NULL spawn_action_id row must remain)", len(rows))
	}
	actions, err := sessRepo.ListUISessionActions(c, []int64{sessGold, sessNull}, []int64{sessNull})
	if err != nil {
		t.Fatalf("ListUISessionActions: %v", err)
	}
	if len(actions) != 1 || actions[0].TargetSessionID != sessNull {
		t.Fatalf("expected fallback action for NULL session %d, got %+v", sessNull, actions)
	}
	installs, err := sessRepo.ListUIInstallations(c, []int64{machID})
	if err != nil {
		t.Fatalf("ListUIInstallations: %v", err)
	}
	if len(installs) != 1 || installs[0].ToolAccountID == nil || *installs[0].ToolAccountID != accID {
		t.Fatalf("unexpected installations: %+v", installs)
	}
	creditInputs := make([]orchestrationports.DeliverySessionCreditInput, 0, len(rows))
	for _, r := range rows {
		creditInputs = append(creditInputs, orchestrationports.DeliverySessionCreditInput{
			SessionID: r.ID, MachineID: r.MachineID, Adapter: r.Adapter,
			AgentType: r.AgentType, Model: "claude-sonnet-5-5", ToolAccountID: r.ToolAccountID, InstallationID: r.InstallationID,
		})
	}
	installations := make([]domain.Installation, 0, len(installs))
	for _, inst := range installs {
		installations = append(installations, domain.Installation{
			ID: inst.ID, MachineID: inst.MachineID, Tool: inst.Tool, ToolAccountID: inst.ToolAccountID, Accounts: inst.Accounts,
		})
	}
	batchedStates, err := orchRepo.GetOwnerCreditAndSuspensionStates(c, userID, creditInputs, installations)
	if err != nil {
		t.Fatalf("GetOwnerCreditAndSuspensionStates: %v", err)
	}
	if got := counter.Count(); got > 4 {
		t.Fatalf("consolidated UI sessions + credit reads issued %d queries, want at most 4", got)
	}

	legCtx, legCounter := dbtrace.WithCounter(ctx)
	legacyStates, err := orchRepo.GetDeliverySessionStates(legCtx, []int64{sessGold, sessNull})
	if err != nil {
		t.Fatalf("GetDeliverySessionStates: %v", err)
	}
	if legCounter.Count() > 3 {
		t.Fatalf("GetDeliverySessionStates issued %d queries, want at most 3 (with consolidated applyCreditPaused)", legCounter.Count())
	}
	for _, sid := range []int64{sessGold, sessNull} {
		b, l := batchedStates[sid], legacyStates[sid]
		if b.Suspended != l.Suspended || b.CreditPaused != l.CreditPaused || !reflect.DeepEqual(b.CreditPausedUntil, l.CreditPausedUntil) {
			t.Fatalf("session %d credit/suspension mismatch: batched=%+v legacy=%+v", sid, b, l)
		}
		if !b.CreditPaused {
			t.Fatalf("session %d expected CreditPaused=true", sid)
		}
	}
}
