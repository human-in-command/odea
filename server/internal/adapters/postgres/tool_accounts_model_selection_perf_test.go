package postgres_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testorchestration"
	"odea/server/internal/testpg"
)

// TestToolAccountsAndModelSelectionQueriesAndParity checks that:
//   - LoadOwnerToolAccountData returns the exact same accounts, quotas, and installations
//     (with installation_accounts and shared subscription models) as separate queries;
//   - ListOpenSessionsForArbitration computes LastOwnMessageAt via a batched GROUP BY
//     in 1 query without correlated per-session scans;
//   - ListUIToolAccounts runs in at most 2 SQL queries and matches GetUIModelSelection.Accounts;
//   - GetUIModelSelection runs in at most 2 SQL queries (#1435).
func TestToolAccountsAndModelSelectionQueriesAndParity(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	authRepo := postgres.NewAuthRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	sessionRepo := postgres.NewSessionRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)

	user, err := authRepo.CreateUser(ctx, domain.User{
		Login:       "perf-pr4-owner",
		DisplayName: "Perf PR4 Owner",
		Email:       "perf-pr4@example.test",
		State:       "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	machA, err := machRepo.CreateMachine(ctx, domain.Machine{
		OwnerUserID: user.ID,
		Name:        "alpha-box",
		Kind:        "machine",
		CreatedAt:   now,
	})
	if err != nil {
		t.Fatalf("create machine A: %v", err)
	}
	machB, err := machRepo.CreateMachine(ctx, domain.Machine{
		OwnerUserID: user.ID,
		Name:        "beta-box",
		Kind:        "machine",
		CreatedAt:   now,
	})
	if err != nil {
		t.Fatalf("create machine B: %v", err)
	}
	retiredMach, err := machRepo.CreateMachine(ctx, domain.Machine{
		OwnerUserID: user.ID,
		Name:        "retired-box",
		Kind:        "machine",
		CreatedAt:   now,
	})
	if err != nil {
		t.Fatalf("create retired machine: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE machines SET retired_at = $1 WHERE id = $2`, now, retiredMach.ID); err != nil {
		t.Fatalf("retire machine: %v", err)
	}

	acc1, err := orchRepo.UpsertToolAccount(ctx, domain.ToolAccount{
		OwnerUserID:   user.ID,
		Provider:      "anthropic",
		Label:         "Claude Primary",
		Type:          domain.AccountTypeSubscription,
		BillingTier:   domain.BillingTierPaid,
		PreferredTool: "claude-code",
		Capabilities:  []byte(`{"tier":"max"}`),
		Key:           "anthropic:primary",
	})
	if err != nil {
		t.Fatalf("upsert acc1: %v", err)
	}
	acc2, err := orchRepo.UpsertToolAccount(ctx, domain.ToolAccount{
		OwnerUserID: user.ID,
		Provider:    "opencode",
		Label:       "OpenCode Free",
		Type:        domain.AccountTypeSubscription,
		BillingTier: domain.BillingTierFree,
		Key:         "opencode:free",
	})
	if err != nil {
		t.Fatalf("upsert acc2: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE tool_accounts
		SET billing_tier_override = 'free', billing_tier_override_at = $1
		WHERE id = $2
	`, now.Add(-time.Hour), acc1.ID); err != nil {
		t.Fatalf("set billing_tier_override: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_at, decided_by)
		VALUES
			($1, 'manual_only', 'confirmed', $3, 'perf-pr4-owner'),
			($1, 'zdr', 'confirmed', $3, 'perf-pr4-owner'),
			($2, 'auto_pick', 'excluded', $3, 'perf-pr4-owner')
	`, acc1.ID, acc2.ID, now); err != nil {
		t.Fatalf("seed tool_account_choices: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO launch_weights (owner_user_id, provider, weight, decided_at)
		VALUES ($1, 'anthropic', 'more', $2)
	`, user.ID, now); err != nil {
		t.Fatalf("seed launch_weights: %v", err)
	}

	util1 := 33.5
	reset1 := now.Add(3 * time.Hour)
	if _, err := orchRepo.UpsertQuota(ctx, user.ID, domain.QuotaWindow{
		ToolAccountID: acc1.ID,
		Scope:         "claude",
		WindowName:    "5h",
		Utilization:   &util1,
		ResetsAt:      &reset1,
		MeasuredAt:    now.Add(-2 * time.Minute),
		Source:        "connector",
		Reliability:   "official",
		Machine:       "alpha-box",
	}); err != nil {
		t.Fatalf("upsert quota 1: %v", err)
	}
	if _, err := orchRepo.UpsertQuota(ctx, user.ID, domain.QuotaWindow{
		ToolAccountID: acc2.ID,
		Scope:         "zen",
		WindowName:    "week",
		Utilization:   nil,
		MeasuredAt:    now.Add(-10 * time.Minute),
		Source:        "connector",
		Reliability:   "observed",
	}); err != nil {
		t.Fatalf("upsert quota 2: %v", err)
	}

	instA, err := orchRepo.UpsertInstallation(ctx, domain.Installation{
		MachineID:     machA.ID,
		Tool:          "claude-code",
		Version:       "1.0.1",
		ToolAccountID: &acc1.ID,
		Capabilities:  []byte(`{"subscription":"sub-anth","models":[{"id":"claude-sonnet-4-5","rank":20,"default":true}]}`),
		MeasuredAt:    &now,
		CompatStatus:  domain.CompatStatusSupported,
	})
	if err != nil {
		t.Fatalf("upsert instA: %v", err)
	}
	instB, err := orchRepo.UpsertInstallation(ctx, domain.Installation{
		MachineID:     machB.ID,
		Tool:          "claude-code",
		Version:       "1.0.2",
		ToolAccountID: &acc1.ID,
		Capabilities:  []byte(`{"subscription":"sub-anth","models":[{"id":"claude-opus-4-5","rank":40}]}`),
		MeasuredAt:    &now,
		CompatStatus:  domain.CompatStatusSupported,
	})
	if err != nil {
		t.Fatalf("upsert instB: %v", err)
	}
	if _, err := orchRepo.UpsertInstallation(ctx, domain.Installation{
		MachineID:    retiredMach.ID,
		Tool:         "opencode",
		Version:      "0.9.0",
		Capabilities: []byte(`{"models":[{"id":"ignored","rank":10}]}`),
		MeasuredAt:   &now,
		CompatStatus: domain.CompatStatusSupported,
	}); err != nil {
		t.Fatalf("upsert retired inst: %v", err)
	}

	slots := 2
	avail := true
	warm := false
	if err := orchRepo.SyncInstallationAccounts(ctx, instA.ID, []domain.InstallationAccount{
		{
			ToolAccountID:  acc1.ID,
			Models:         []byte(`["claude-sonnet-4-5"]`),
			MaxSlots:       &slots,
			AvailableSlots: &slots,
			Available:      &avail,
			Status:         "ready",
			Warm:           &warm,
			MeasuredAt:     &now,
		},
		{
			ToolAccountID: acc2.ID,
			Status:        "busy",
		},
	}); err != nil {
		t.Fatalf("sync instA accounts: %v", err)
	}
	if err := orchRepo.UpsertInstallationAccount(ctx, domain.InstallationAccount{
		InstallationID: instB.ID, ToolAccountID: acc1.ID, IsDefault: true,
		Models: []byte(`[{"id":"claude-opus-4-5","rank":40}]`), MeasuredAt: &now,
	}); err != nil {
		t.Fatalf("upsert instB account: %v", err)
	}

	// Seed open, ended, and retired-machine sessions plus messages to verify
	// batched GROUP BY LastOwnMessageAt semantics.
	agentA, err := sessionRepo.GetOrCreateAgent(ctx, machA.ID, "claude-code", "agent-a", "odea", now)
	if err != nil {
		t.Fatalf("create agentA: %v", err)
	}
	agentB, err := sessionRepo.GetOrCreateAgent(ctx, machB.ID, "opencode", "agent-b", "odea", now)
	if err != nil {
		t.Fatalf("create agentB: %v", err)
	}
	agentRetired, err := sessionRepo.GetOrCreateAgent(ctx, retiredMach.ID, "opencode", "agent-ret", "odea", now)
	if err != nil {
		t.Fatalf("create agentRetired: %v", err)
	}

	sess1, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: agentA.ID, Code: "pr401", Adapter: "claude", WakeMode: "push", StartedAt: now.Add(-30 * time.Minute),
	})
	if err != nil {
		t.Fatalf("create sess1: %v", err)
	}
	sess2, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: agentB.ID, Code: "pr402", Adapter: "opencode", WakeMode: "push", StartedAt: now.Add(-25 * time.Minute),
	})
	if err != nil {
		t.Fatalf("create sess2: %v", err)
	}
	sessEnded, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: agentA.ID, Code: "pr403", Adapter: "claude", WakeMode: "push", StartedAt: now.Add(-40 * time.Minute),
	})
	if err != nil {
		t.Fatalf("create sessEnded: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET ended_at = $1, end_reason = 'detached' WHERE id = $2`, now.Add(-5*time.Minute), sessEnded.ID); err != nil {
		t.Fatalf("end sessEnded: %v", err)
	}
	if _, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: agentRetired.ID, Code: "pr404", Adapter: "opencode", WakeMode: "push", StartedAt: now.Add(-15 * time.Minute),
	}); err != nil {
		t.Fatalf("create sessRetired: %v", err)
	}

	th, err := msgRepo.CreateThread(ctx, domain.Thread{
		Subject:        "PR4 arbitration check",
		CreatedBy:      agentA.ID,
		CreatedSession: &sess1.ID,
		CreatedAt:      now,
		Scope:          domain.ThreadScopePersonal,
		OwnerUserID:    &user.ID,
	})
	if err != nil {
		t.Fatalf("create thread: %v", err)
	}
	wantSess1MsgAt := now.Add(-3 * time.Minute)
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at, deleted_at, deleted_reason)
		VALUES
			($1, $2, 'message', $3,   $4, 'older',           $5, NULL, NULL),
			($1, $2, 'message', $3,   $4, 'latest-valid',    $6, NULL, NULL),
			($1, $2, 'system',  NULL, $4, 'ignored-system',  $7, NULL, NULL),
			($1, $2, 'message', $3,   $4, 'ignored-deleted', $7, $7,   'test')
	`, th.ID, user.ID, agentA.ID, sess1.ID, now.Add(-8*time.Minute), wantSess1MsgAt, now.Add(-1*time.Minute)); err != nil {
		t.Fatalf("seed messages: %v", err)
	}

	// 1. Consolidated LoadOwnerToolAccountData matches the 3 separate queries and runs in 1 query.
	separateCtx, sepCounter := dbtrace.WithCounter(ctx)
	sepAccounts, err := orchRepo.ListToolAccountsByOwner(separateCtx, user.ID)
	if err != nil {
		t.Fatalf("ListToolAccountsByOwner: %v", err)
	}
	sepQuotas, err := orchRepo.ListQuotasByOwner(separateCtx, user.ID)
	if err != nil {
		t.Fatalf("ListQuotasByOwner: %v", err)
	}
	sepInstallations, err := orchRepo.ListInstallationsByOwner(separateCtx, user.ID)
	if err != nil {
		t.Fatalf("ListInstallationsByOwner: %v", err)
	}
	sepQueries := sepCounter.Count()

	consolCtx, consolCounter := dbtrace.WithCounter(ctx)
	consol, err := orchRepo.LoadOwnerToolAccountData(consolCtx, user.ID)
	if err != nil {
		t.Fatalf("LoadOwnerToolAccountData: %v", err)
	}
	consolQueries := consolCounter.Count()

	if consolQueries != 1 {
		t.Fatalf("LoadOwnerToolAccountData issued %d queries, want 1 (separate: %d)", consolQueries, sepQueries)
	}
	if consolQueries >= sepQueries {
		t.Fatalf("LoadOwnerToolAccountData did not reduce queries: %d vs %d", consolQueries, sepQueries)
	}
	for i := range sepAccounts {
		sepAccounts[i].CreatedAt = sepAccounts[i].CreatedAt.UTC()
		if sepAccounts[i].BillingTierOverrideAt != nil {
			v := sepAccounts[i].BillingTierOverrideAt.UTC()
			sepAccounts[i].BillingTierOverrideAt = &v
		}
	}
	for i := range sepQuotas {
		sepQuotas[i].MeasuredAt = sepQuotas[i].MeasuredAt.UTC()
		if sepQuotas[i].ResetsAt != nil {
			v := sepQuotas[i].ResetsAt.UTC()
			sepQuotas[i].ResetsAt = &v
		}
	}
	for i := range sepInstallations {
		if sepInstallations[i].MeasuredAt != nil {
			v := sepInstallations[i].MeasuredAt.UTC()
			sepInstallations[i].MeasuredAt = &v
		}
		for j := range sepInstallations[i].Accounts {
			if sepInstallations[i].Accounts[j].MeasuredAt != nil {
				v := sepInstallations[i].Accounts[j].MeasuredAt.UTC()
				sepInstallations[i].Accounts[j].MeasuredAt = &v
			}
		}
	}
	if !reflect.DeepEqual(consol.Accounts, sepAccounts) {
		t.Fatalf("Accounts mismatch:\n consolidated: %+v\n separate:     %+v", consol.Accounts, sepAccounts)
	}
	if !reflect.DeepEqual(consol.Quotas, sepQuotas) {
		t.Fatalf("Quotas mismatch:\n consolidated: %+v\n separate:     %+v", consol.Quotas, sepQuotas)
	}
	if !reflect.DeepEqual(consol.Installations, sepInstallations) {
		t.Fatalf("Installations mismatch:\n consolidated: %+v\n separate:     %+v", consol.Installations, sepInstallations)
	}

	// 2. ListOpenSessionsForArbitration runs in 1 query and computes LastOwnMessageAt accurately.
	arbCtx, arbCounter := dbtrace.WithCounter(ctx)
	arbSessions, err := orchRepo.ListOpenSessionsForArbitration(arbCtx, user.ID)
	if err != nil {
		t.Fatalf("ListOpenSessionsForArbitration: %v", err)
	}
	if arbCounter.Count() != 1 {
		t.Fatalf("ListOpenSessionsForArbitration issued %d queries, want 1", arbCounter.Count())
	}
	if len(arbSessions) != 2 || arbSessions[0].SessionID != sess1.ID || arbSessions[1].SessionID != sess2.ID {
		t.Fatalf("unexpected open arbitration sessions: %+v", arbSessions)
	}
	if arbSessions[0].LastOwnMessageAt == nil || !arbSessions[0].LastOwnMessageAt.Equal(wantSess1MsgAt) {
		t.Fatalf("sess1 LastOwnMessageAt = %v, want %v", arbSessions[0].LastOwnMessageAt, wantSess1MsgAt)
	}
	if arbSessions[1].LastOwnMessageAt != nil {
		t.Fatalf("sess2 LastOwnMessageAt = %v, want nil", arbSessions[1].LastOwnMessageAt)
	}

	// 3. Service-level dbtrace ceilings and response parity.
	svc := testorchestration.New(nil, orchRepo, machRepo, sessionRepo, nil, nil, ports.NewFakeClock(now))
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: user.ID}

	lightCtx, lightCounter := dbtrace.WithCounter(ctx)
	lightAccounts, err := svc.ToolAccounts().ListUIToolAccounts(lightCtx, actor)
	if err != nil {
		t.Fatalf("ListUIToolAccounts: %v", err)
	}
	if got := lightCounter.Count(); got > 2 {
		t.Fatalf("ListUIToolAccounts issued %d queries, want at most 2", got)
	}

	fullCtx, fullCounter := dbtrace.WithCounter(ctx)
	fullView, err := svc.ToolAccounts().GetUIModelSelection(fullCtx, actor)
	if err != nil {
		t.Fatalf("GetUIModelSelection: %v", err)
	}
	if got := fullCounter.Count(); got > 2 {
		t.Fatalf("GetUIModelSelection issued %d queries, want at most 2", got)
	}
	if !reflect.DeepEqual(lightAccounts, fullView.Accounts) {
		t.Fatalf("ListUIToolAccounts differs from GetUIModelSelection.Accounts:\n light: %+v\n full:  %+v", lightAccounts, fullView.Accounts)
	}
}
