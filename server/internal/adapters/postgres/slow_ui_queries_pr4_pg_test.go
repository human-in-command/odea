package postgres_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

// TestBatchedUIReadsMatchPerItemReads (#1435) checks, on PostgreSQL, that the
// consolidated model-selection read, the batched inventory choices and the
// batched handoff returns give what the per-item reads give, in fewer queries,
// and that a handoff launch is told by its handoffs row, not by its parameters.
func TestBatchedUIReadsMatchPerItemReads(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	authRepo := postgres.NewAuthRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	sessionRepo := postgres.NewSessionRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)

	user, err := authRepo.CreateUser(ctx, domain.User{
		Login: "perf-pr4-batch", DisplayName: "Perf PR4 Batch", Email: "perf-pr4-batch@example.test", State: "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	machA, err := machRepo.CreateMachine(ctx, domain.Machine{OwnerUserID: user.ID, Name: "batch-a", Kind: "machine", CreatedAt: now})
	if err != nil {
		t.Fatalf("create machine A: %v", err)
	}
	machB, err := machRepo.CreateMachine(ctx, domain.Machine{OwnerUserID: user.ID, Name: "batch-b", Kind: "machine", CreatedAt: now})
	if err != nil {
		t.Fatalf("create machine B: %v", err)
	}
	acc, err := orchRepo.UpsertToolAccount(ctx, domain.ToolAccount{
		OwnerUserID: user.ID, Provider: "anthropic", Label: "Claude", Type: domain.AccountTypeSubscription,
		BillingTier: domain.BillingTierPaid, Key: "anthropic:batch",
	})
	if err != nil {
		t.Fatalf("upsert tool account: %v", err)
	}
	inst, err := orchRepo.UpsertInstallation(ctx, domain.Installation{
		MachineID: machA.ID, Tool: "claude-code", Version: "1.0.0",
		MeasuredAt: &now, CompatStatus: domain.CompatStatusSupported,
	})
	if err != nil {
		t.Fatalf("upsert installation: %v", err)
	}
	if err := orchRepo.UpsertInstallationAccount(ctx, domain.InstallationAccount{
		InstallationID: inst.ID, ToolAccountID: acc.ID, IsDefault: true, MeasuredAt: &now,
	}); err != nil {
		t.Fatalf("upsert installation account: %v", err)
	}
	agent, err := sessionRepo.GetOrCreateAgent(ctx, machA.ID, "claude-code", "batch-agent", "odea", now)
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	oldSess, err := sessionRepo.CreateSession(ctx, domain.Session{AgentID: agent.ID, Code: "bt001", Adapter: "claude", WakeMode: "push", StartedAt: now.Add(-time.Hour)})
	if err != nil {
		t.Fatalf("create old session: %v", err)
	}
	succSess, err := sessionRepo.CreateSession(ctx, domain.Session{AgentID: agent.ID, Code: "bt002", Adapter: "claude", WakeMode: "push", StartedAt: now.Add(-30 * time.Minute)})
	if err != nil {
		t.Fatalf("create successor session: %v", err)
	}

	// Three done spawn actions: a fresh launch, a handoff launch tied to its
	// handoffs row and carrying handoff_id, and an older handoff launch whose
	// parameters carry no handoff_id but which has its handoffs row.
	seedSpawn := func(params string, at time.Time) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO actions (type, target_installation_id, target_tool_account_id, requester_kind, requester_handle, depth, state, parameters, requested_at, finished_at)
			VALUES ($1, $2, $3, 'operator', 'perf-pr4-batch@odea', 1, 'done', $4::jsonb, $5, $5) RETURNING id
		`, domain.ActionTypeSessionSpawn, inst.ID, acc.ID, params, at).Scan(&id); err != nil {
			t.Fatalf("seed spawn action: %v", err)
		}
		return id
	}
	freshAt := now.Add(-3 * time.Hour)
	freshID := seedSpawn(`{"tool":"claude-code"}`, freshAt)
	if _, err := pool.Exec(ctx, `UPDATE sessions SET spawn_action_id = $1, model = 'claude-opus-5-6' WHERE id = $2`, freshID, oldSess.ID); err != nil {
		t.Fatalf("link fresh session to spawn action: %v", err)
	}
	seedHandoff := func(actionID int64, doneAt time.Time) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, handoff_note, action_id, successor_session_id, done_at)
			VALUES ($1, $2, 'done', 'operator', 'perf-pr4-batch@odea', $3, 'Batch test note.', $4, $5, $6) RETURNING id
		`, oldSess.ID, agent.ID, user.ID, actionID, succSess.ID, doneAt).Scan(&id); err != nil {
			t.Fatalf("seed handoff: %v", err)
		}
		return id
	}
	withParamID := seedSpawn(`{"tool":"claude-code","handoff_id":1}`, now.Add(-2*time.Hour))
	withoutParamID := seedSpawn(`{"tool":"claude-code"}`, now.Add(-time.Hour))
	h1 := seedHandoff(withParamID, now.Add(-2*time.Hour))
	h2 := seedHandoff(withoutParamID, now.Add(-time.Hour))

	launches, err := orchRepo.ListProviderLastLaunches(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListProviderLastLaunches: %v", err)
	}
	if len(launches) != 1 || launches[0].Provider != "anthropic" || launches[0].Model != "claude-opus-5-6" || !launches[0].At.Equal(freshAt) {
		t.Fatalf("last launches = %+v, want only the fresh launch of claude-opus-5-6 at %v (handoff launches excluded by their handoffs row)", launches, freshAt)
	}

	// Consolidated model-selection read: one query, same data as the separate reads.
	if _, err := pool.Exec(ctx, `
		INSERT INTO user_level_overrides (owner_user_id, tool, provider, model_id, rank, updated_at)
		VALUES ($1, 'claude-code', 'anthropic', 'claude-opus-5-5', 0, $2)
	`, user.ID, now); err != nil {
		t.Fatalf("seed overrides: %v", err)
	}
	if err := orchRepo.UpsertUserLevelModelChoices(ctx, user.ID, []domain.LevelModelChoice{
		{Tool: "claude-code", Provider: "anthropic", LevelRank: domain.ExpertRank, ModelID: "claude-opus-5-5"},
	}, nil, now); err != nil {
		t.Fatalf("seed choices: %v", err)
	}
	cCtx, cCounter := dbtrace.WithCounter(ctx)
	data, err := orchRepo.LoadOwnerModelSelectionData(cCtx, user.ID)
	if err != nil {
		t.Fatalf("LoadOwnerModelSelectionData: %v", err)
	}
	if got := cCounter.Count(); got != 1 {
		t.Fatalf("LoadOwnerModelSelectionData issued %d queries, want 1", got)
	}
	wantAuto, err := orchRepo.GetUserAutoSwitchOnUnavailable(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetUserAutoSwitchOnUnavailable: %v", err)
	}
	wantOverrides, err := orchRepo.ListUserLevelOverrides(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListUserLevelOverrides: %v", err)
	}
	wantChoices, err := orchRepo.ListUserLevelModelChoices(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListUserLevelModelChoices: %v", err)
	}
	if data.AutoSwitchOnUnavailable != wantAuto {
		t.Fatalf("AutoSwitchOnUnavailable = %v, want %v", data.AutoSwitchOnUnavailable, wantAuto)
	}
	if len(data.LevelOverrides) != len(wantOverrides) || len(data.LevelChoices) != len(wantChoices) {
		t.Fatalf("level data = %d overrides / %d choices, want %d / %d", len(data.LevelOverrides), len(data.LevelChoices), len(wantOverrides), len(wantChoices))
	}
	if len(data.LastLaunches) != len(launches) {
		t.Fatalf("LastLaunches = %+v, want %+v", data.LastLaunches, launches)
	}
	for i := range launches {
		if data.LastLaunches[i].Provider != launches[i].Provider ||
			data.LastLaunches[i].AccountID != launches[i].AccountID ||
			data.LastLaunches[i].Model != launches[i].Model ||
			!data.LastLaunches[i].At.Equal(launches[i].At) {
			t.Fatalf("LastLaunches[%d] = %+v, want %+v", i, data.LastLaunches[i], launches[i])
		}
	}
	wantAccounts, err := orchRepo.LoadOwnerToolAccountData(ctx, user.ID)
	if err != nil {
		t.Fatalf("LoadOwnerToolAccountData: %v", err)
	}
	if !reflect.DeepEqual(data.OwnerToolAccountData, wantAccounts) {
		t.Fatalf("tool account data differs:\n got:  %+v\n want: %+v", data.OwnerToolAccountData, wantAccounts)
	}

	// Batched inventory choices: same rows per machine, one query.
	for _, c := range []domain.InventoryChoice{
		{MachineID: machA.ID, Kind: "tool", Key: "claude-code", State: "confirmed", DecidedAt: now, DecidedBy: "perf"},
		{MachineID: machA.ID, Kind: "tool", Key: "opencode", State: "excluded", DecidedAt: now, DecidedBy: "perf"},
		{MachineID: machB.ID, Kind: "tool", Key: "pi", State: "confirmed", DecidedAt: now, DecidedBy: "perf"},
	} {
		if _, err := orchRepo.UpsertInventoryChoice(ctx, c); err != nil {
			t.Fatalf("seed inventory choice: %v", err)
		}
	}
	icCtx, icCounter := dbtrace.WithCounter(ctx)
	byMachine, err := orchRepo.ListInventoryChoicesByMachines(icCtx, []int64{machA.ID, machB.ID})
	if err != nil {
		t.Fatalf("ListInventoryChoicesByMachines: %v", err)
	}
	if got := icCounter.Count(); got != 1 {
		t.Fatalf("ListInventoryChoicesByMachines issued %d queries, want 1", got)
	}
	for _, id := range []int64{machA.ID, machB.ID} {
		want, err := orchRepo.ListInventoryChoicesByMachine(ctx, id)
		if err != nil {
			t.Fatalf("ListInventoryChoicesByMachine(%d): %v", id, err)
		}
		if !reflect.DeepEqual(byMachine[id], want) {
			t.Fatalf("machine %d choices = %+v, want %+v", id, byMachine[id], want)
		}
	}

	// Batched handoff returns: h1 returned (successor message after done_at), h2 not.
	th, err := postgres.NewMessagingRepo(pool).CreateThread(ctx, domain.Thread{
		Subject: "batch returns", CreatedBy: agent.ID, CreatedSession: &succSess.ID, CreatedAt: now,
		Scope: domain.ThreadScopePersonal, OwnerUserID: &user.ID,
	})
	if err != nil {
		t.Fatalf("create thread: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'message', $3, $4, 'back', $5)
	`, th.ID, user.ID, agent.ID, succSess.ID, now.Add(-90*time.Minute)); err != nil {
		t.Fatalf("seed return message: %v", err)
	}
	rCtx, rCounter := dbtrace.WithCounter(ctx)
	returns, err := orchRepo.ListHandoffReturnTimestamps(rCtx, []int64{h1, h2})
	if err != nil {
		t.Fatalf("ListHandoffReturnTimestamps: %v", err)
	}
	if got := rCounter.Count(); got != 1 {
		t.Fatalf("ListHandoffReturnTimestamps issued %d queries, want 1", got)
	}
	for _, id := range []int64{h1, h2} {
		want, err := orchRepo.GetHandoffReturnTimestamp(ctx, id)
		if err != nil {
			t.Fatalf("GetHandoffReturnTimestamp(%d): %v", id, err)
		}
		got, ok := returns[id]
		if (want == nil) == ok || (want != nil && !got.Equal(*want)) {
			t.Fatalf("handoff %d return = (%v, %v), want %v", id, got, ok, want)
		}
	}
}
