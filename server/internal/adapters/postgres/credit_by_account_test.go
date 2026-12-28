package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/server/internal/testpg"
)

// Two accounts of one provider, on a tool that runs both at once: what the queries
// read lets the domain tell their sessions apart, and judges by provider the session
// whose account is unknown.
func TestCreditIsReadByAccount(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	userID := one(`INSERT INTO users (login, display_name, email, state) VALUES ('ca-owner', 'CA Owner', 'ca@example.test', 'active') RETURNING id`)
	machID := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('ca-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
	account := func(key string) int64 {
		return one(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier) VALUES ($1, 'anthropic', $2, 'subscription', $2, 'paid') RETURNING id`, userID, key)
	}
	accA, accB := account("ca-a"), account("ca-b")
	instID := one(`INSERT INTO installations (machine_id, tool, version, capabilities, parallel_accounts, measured_at)
		VALUES ($1, 'claude-code', '1.0', '{"parallel_accounts":true}'::jsonb, TRUE, $2) RETURNING id`, machID, now)
	for i, acc := range []int64{accA, accB} {
		exec(`INSERT INTO installation_accounts (installation_id, tool_account_id, is_default, models) VALUES ($1, $2, $3, '["claude-sonnet-5-5"]'::jsonb)`, instID, acc, i == 0)
	}
	session := func(code string, acc *int64) int64 {
		agentID := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'claude-code', 'repo', $3, $3) RETURNING id`, machID, code, now)
		return one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, tool_account_id, installation_id, model, started_at, last_seen_at)
			VALUES ($1, $2, 'claude-code', 'push', $3, $4, 'claude-sonnet-5-5', $5, $5) RETURNING id`, agentID, code, acc, instID, now)
	}
	onA, onB, unknown := session("ca001", &accA), session("ca002", &accB), session("ca003", nil)

	orchRepo := postgres.NewOrchestrationRepo(pool).WithClock(ports.NewFakeClock(now))
	sessionRepo, workerRepo := postgres.NewSessionRepo(pool), postgres.NewWorkerRepo(pool)

	type held struct{ paused, suspended bool }
	// The three ways to read a delivery state agree.
	check := func(step string, want map[int64]held) {
		t.Helper()
		many, err := orchRepo.GetDeliverySessionStates(ctx, []int64{onA, onB, unknown})
		if err != nil {
			t.Fatalf("%s: GetDeliverySessionStates: %v", step, err)
		}
		rows, err := sessionRepo.ListUIInstallations(ctx, []int64{machID})
		if err != nil {
			t.Fatalf("%s: ListUIInstallations: %v", step, err)
		}
		var insts []domain.Installation
		for _, r := range rows {
			insts = append(insts, domain.Installation{ID: r.ID, MachineID: r.MachineID, Tool: r.Tool, Capabilities: r.Capabilities, ToolAccountID: r.ToolAccountID, Accounts: r.Accounts})
		}
		var inputs []orchestrationports.DeliverySessionCreditInput
		for id, acc := range map[int64]*int64{onA: &accA, onB: &accB, unknown: nil} {
			inputs = append(inputs, orchestrationports.DeliverySessionCreditInput{
				SessionID: id, MachineID: machID, Adapter: "claude-code", AgentType: "claude-code",
				Model: "claude-sonnet-5-5", ToolAccountID: acc, InstallationID: &instID,
			})
		}
		listed, err := orchRepo.GetOwnerCreditAndSuspensionStates(ctx, userID, inputs, insts)
		if err != nil {
			t.Fatalf("%s: GetOwnerCreditAndSuspensionStates: %v", step, err)
		}
		for id, w := range want {
			single, err := orchRepo.GetDeliverySessionState(ctx, id)
			if err != nil {
				t.Fatalf("%s: GetDeliverySessionState: %v", step, err)
			}
			for source, st := range map[string]domain.DeliverySessionState{"one": single, "many": many[id], "list": listed[id]} {
				if (held{st.CreditPaused, st.Suspended}) != w {
					t.Errorf("%s: session %d (%s) paused = %v, suspended = %v, want %+v", step, id, source, st.CreditPaused, st.Suspended, w)
				}
			}
		}
	}

	check("nothing wrong", map[int64]held{onA: {}, onB: {}, unknown: {}})

	exec(`INSERT INTO quotas (tool_account_id, window_name, utilization, resets_at, measured_at, source, reliability) VALUES ($1, '5h', 100, $2, $3, 's', 'official')`, accA, now.Add(time.Hour), now)
	check("A exhausted", map[int64]held{onA: {paused: true}, onB: {}, unknown: {paused: true}})
	exec(`DELETE FROM quotas`)

	mark := func(acc int64, state string) {
		exec(`INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_at, decided_by, switches_sessions)
			VALUES ($1, 'suspended', $2, $3, 'op', TRUE)
			ON CONFLICT (tool_account_id, kind) DO UPDATE SET state = EXCLUDED.state`, acc, state, now.Add(-time.Hour))
	}
	mark(accA, "confirmed")
	check("A suspended, B without a mark stays active", map[int64]held{onA: {suspended: true}, onB: {}, unknown: {suspended: true}})
	mark(accB, "excluded")
	check("A suspended, B resumed", map[int64]held{onA: {suspended: true}, onB: {}, unknown: {suspended: true}})

	// The mark reaches every reader with its three states.
	fromWorker, err := workerRepo.ListOwnerToolAccounts(ctx, userID)
	if err != nil {
		t.Fatalf("worker ListOwnerToolAccounts: %v", err)
	}
	fromOrch, err := orchRepo.ListToolAccountsByOwner(ctx, userID)
	if err != nil {
		t.Fatalf("ListToolAccountsByOwner: %v", err)
	}
	fromLaunch, err := postgres.NewUIRepo(pool).ListSuspensionMarks(ctx, userID)
	if err != nil {
		t.Fatalf("ListSuspensionMarks: %v", err)
	}
	for source, accounts := range map[string][]domain.ToolAccount{"worker": fromWorker, "orchestration": fromOrch, "launch": fromLaunch} {
		for _, acc := range accounts {
			if acc.Suspended != (acc.ID == accA) || acc.Resumed != (acc.ID == accB) {
				t.Errorf("%s: account %d suspended = %v, resumed = %v", source, acc.ID, acc.Suspended, acc.Resumed)
			}
		}
	}

	// The tool is connected to B alone: the account recorded on the session of A is stale.
	exec(`DELETE FROM installation_accounts WHERE tool_account_id = $1`, accA)
	exec(`UPDATE installation_accounts SET is_default = TRUE WHERE installation_id = $1 AND tool_account_id = $2`, instID, accB)
	check("the tool left A", map[int64]held{onA: {}, onB: {}})

	// A launch names its account; one that names none keeps saying so.
	for _, acc := range []*int64{&accA, nil} {
		one(`INSERT INTO actions (type, target_installation_id, target_tool_account_id, requester_kind, requester_handle, depth, state, parameters, requested_at, finished_at)
			VALUES ('odea/host.session.spawn', $1, $2, 'operator', 'op@ca-box', 1, 'failed', '{}'::jsonb, $3, $3) RETURNING id`, instID, acc, now)
	}
	outcomes, err := workerRepo.ListRecentProviderLaunchOutcomes(ctx, userID, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("ListRecentProviderLaunchOutcomes: %v", err)
	}
	if len(outcomes) != 2 || outcomes[0].AccountID != 0 || outcomes[1].AccountID != accA || outcomes[0].Provider != "anthropic" {
		t.Fatalf("outcomes = %+v, want one of no known account, then one of account %d", outcomes, accA)
	}
	open, err := workerRepo.ListOpenCreditSessions(ctx, userID, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("ListOpenCreditSessions: %v", err)
	}
	if len(open) != 3 {
		t.Fatalf("open sessions = %d, want 3", len(open))
	}
	for _, s := range open {
		if s.InstallationID == nil || *s.InstallationID != instID {
			t.Errorf("session %d: installation = %v, want %d", s.SessionID, s.InstallationID, instID)
		}
	}
}
