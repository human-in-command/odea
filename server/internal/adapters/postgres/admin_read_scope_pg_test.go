package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
)

// TestAdminReadScopeQueriesPG17 verifies every working-read and admin-card
// repository query against PostgreSQL 17 with two primary accounts (regular
// owner Alice vs non-member platform administrator Bob), plus a team member
// (Carol) and an organization guest (Dave).
func TestAdminReadScopeQueriesPG17(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed exec: %v\n%s", err, query)
		}
	}
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed insert: %v\n%s", err, query)
		}
		return id
	}

	// Accounts: Alice (regular owner), Bob (platform admin outside Alice's team),
	// Carol (member of Alice's team), Dave (org guest also listed in team_members).
	alice := insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ('alice-rs', 'Alice', 'alice-rs@example.test', FALSE, 'active', $1) RETURNING id`, now)
	bobAdmin := insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ('bob-admin', 'Bob Admin', 'bob-admin@example.test', TRUE, 'active', $1) RETURNING id`, now)
	carol := insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ('carol-mem', 'Carol', 'carol-mem@example.test', FALSE, 'active', $1) RETURNING id`, now)
	daveGuest := insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ('dave-gst', 'Dave Guest', 'dave-gst@example.test', FALSE, 'active', $1) RETURNING id`, now)

	orgID := insert(`INSERT INTO organizations (name, created_at) VALUES ('org-rs', $1) RETURNING id`, now)
	teamID := insert(`INSERT INTO teams (organization_id, name, is_default, created_at)
		VALUES ($1, 'team-alpha', TRUE, $2) RETURNING id`, orgID, now)
	exec(`INSERT INTO memberships (organization_id, user_id, role, created_at) VALUES
		($1, $2, 'owner', $5), ($1, $3, 'member', $5), ($1, $4, 'guest', $5)`,
		orgID, alice, carol, daveGuest, now)
	exec(`INSERT INTO team_members (team_id, user_id, created_at) VALUES
		($1, $2, $5), ($1, $3, $5), ($1, $4, $5)`,
		teamID, alice, carol, daveGuest, now)

	// Machines, agents, sessions (open, ended, ancestor) for Alice and Bob.
	aliceMach := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'alice-box', 'machine', $2) RETURNING id`, alice, now)
	bobMach := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'bob-box', 'machine', $2) RETURNING id`, bobAdmin, now)

	aliceAgent := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'codex', 'alice-dev', 'repo-a', $2, $2) RETURNING id`, aliceMach, now)
	bobAgent := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'codex', 'bob-dev', 'repo-b', $2, $2) RETURNING id`, bobMach, now)

	aliceAncSess := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at, ended_at)
		VALUES ($1, 'aanc1', 'codex', 'push', $2, $2, $2) RETURNING id`, aliceAgent, now.Add(-time.Hour))
	aliceSess := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at, relaunch_of)
		VALUES ($1, 'aliv1', 'codex', 'push', $2, $2, $3) RETURNING id`, aliceAgent, now, aliceAncSess)
	bobSess := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'bliv1', 'codex', 'push', $2, $2) RETURNING id`, bobAgent, now)

	// Threads: Alice's personal, Alice's open team thread (team visibility), Alice's participants-only team thread.
	thPersonal := insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Alice personal', $1, $2, 'open', 'personal', $3, $2) RETURNING id`, aliceAgent, now, alice)
	thTeamOpen := insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, team_id, team_visibility, last_activity_at)
		VALUES ('Alpha open', $1, $2, 'open', 'team', $3, 'team', $2) RETURNING id`, aliceAgent, now, teamID)
	thTeamParts := insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, team_id, team_visibility, last_activity_at)
		VALUES ('Alpha private', $1, $2, 'open', 'team', $3, 'participants', $2) RETURNING id`, aliceAgent, now, teamID)

	exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'creator', $4)`, thTeamOpen, aliceAgent, aliceSess, now)

	// Messages + requests in Alice's threads.
	exec(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'message', $3, $4, 'personal msg', $5)`, thPersonal, alice, aliceAgent, aliceSess, now)
	reqMsgID := insert(`INSERT INTO messages (thread_id, team_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'request', $3, $4, 'team request', $5) RETURNING id`, thTeamOpen, teamID, aliceAgent, aliceSess, now)
	exec(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3)`, reqMsgID, bobAgent, bobSess)

	// Subscriptions, choices, quotas, aliases, and data marks for Alice and Bob.
	aliceAcc := insert(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, created_at)
		VALUES ($1, 'openai', 'Alice Sub', 'subscription', 'openai:alice-rs', $2) RETURNING id`, alice, now)
	bobAcc := insert(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, created_at)
		VALUES ($1, 'openai', 'Bob Sub', 'subscription', 'openai:bob-admin', $2) RETURNING id`, bobAdmin, now)
	exec(`INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_at, decided_by) VALUES
		($1, 'manual_only', 'confirmed', $3, 'alice'), ($2, 'manual_only', 'confirmed', $3, 'bob'),
		($1, 'zdr', 'confirmed', $3, 'alice'), ($2, 'zdr', 'confirmed', $3, 'bob')`,
		aliceAcc, bobAcc, now)
	exec(`INSERT INTO quotas (tool_account_id, scope, window_name, utilization, measured_at, source, reliability) VALUES
		($1, 'account', '5h', 12, $3, 'api', 'official'), ($2, 'account', '5h', 34, $3, 'api', 'official')`,
		aliceAcc, bobAcc, now)
	exec(`INSERT INTO tool_account_aliases (owner_user_id, key, tool_account_id, machine, set_at, set_by_user) VALUES
		($1, 'alias:alice', $3, 'alice-box', $5, 'alice'), ($2, 'alias:bob', $4, 'bob-box', $5, 'bob')`,
		alice, bobAdmin, aliceAcc, bobAcc, now)

	// Audit log: Alice's entry, Bob's entry, Alice's agent entry (no user ID), server system entry (no user ID).
	exec(`INSERT INTO audit_log (at, actor_kind, actor_user_id, action) VALUES
		($1, 'user', $2, 'alice.action'), ($1, 'user', $3, 'bob.action')`, now, alice, bobAdmin)
	exec(`INSERT INTO audit_log (at, actor_kind, actor_agent_id, action) VALUES
		($1, 'agent', $2, 'alice.agent_action')`, now, aliceAgent)
	exec(`INSERT INTO audit_log (at, actor_kind, action) VALUES
		($1, 'system', 'server.maintenance')`, now)

	// Command usage & conduct events for both Alice's and Bob's agents.
	cmdRepo := postgres.NewCommandUsageRepo(pool)
	if err := cmdRepo.AddCommandUsage(ctx, aliceMach, now, []domain.CommandUsageTotal{
		{SessionID: aliceSess, Command: "read", Outcome: domain.CommandOutcomeOK, LeMS: 100, Uses: 5},
	}); err != nil {
		t.Fatalf("seed alice command usage: %v", err)
	}
	if err := cmdRepo.AddCommandUsage(ctx, bobMach, now, []domain.CommandUsageTotal{
		{SessionID: bobSess, Command: "read", Outcome: domain.CommandOutcomeOK, LeMS: 100, Uses: 3},
	}); err != nil {
		t.Fatalf("seed bob command usage: %v", err)
	}
	condRepo := postgres.NewConductRepo(pool)
	if err := condRepo.RecordConductEvent(ctx, domain.ConductEventRecord{
		At: now, Rule: domain.ConductRuleJournal, Outcome: domain.ConductOutcomeReminded,
		AgentID: &aliceAgent, SessionID: &aliceSess, OwnerUserID: &alice,
	}); err != nil {
		t.Fatalf("seed alice conduct: %v", err)
	}
	if err := condRepo.RecordConductEvent(ctx, domain.ConductEventRecord{
		At: now, Rule: domain.ConductRuleJournal, Outcome: domain.ConductOutcomeBlocked,
		AgentID: &bobAgent, SessionID: &bobSess, OwnerUserID: &bobAdmin,
	}); err != nil {
		t.Fatalf("seed bob conduct: %v", err)
	}

	msgRepo := postgres.NewMessagingRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	projRepo := postgres.NewProjectsRepo(pool)
	uiRepo := postgres.NewUIRepo(pool)

	t.Run("messaging threads, requests, working state, and UI post recipients", func(t *testing.T) {
		// Bob (non-member admin) has no team memberships -> sees 0 of Alice's threads.
		bobTeams, err := msgRepo.ListUserTeamIDs(ctx, bobAdmin)
		if err != nil || len(bobTeams) != 0 {
			t.Fatalf("ListUserTeamIDs(bobAdmin) = %v, %v", bobTeams, err)
		}
		if ids, err := msgRepo.ListThreadIDs(ctx, domain.ThreadFilter{OwnerUserID: bobAdmin, TeamIDs: bobTeams}); err != nil || len(ids) != 0 {
			t.Fatalf("ListThreadIDs(bobAdmin) = %v, %v, want empty", ids, err)
		}
		if list, total, err := msgRepo.ListThreads(ctx, domain.ThreadFilter{OwnerUserID: bobAdmin, TeamIDs: bobTeams}); err != nil || total != 0 || len(list) != 0 {
			t.Fatalf("ListThreads(bobAdmin) = (%d, %d, %v), want empty", len(list), total, err)
		}
		// Carol (team member) sees open team thread only; Dave (org guest) sees none.
		carolTeams, _ := msgRepo.ListUserTeamIDs(ctx, carol)
		if ids, err := msgRepo.ListThreadIDs(ctx, domain.ThreadFilter{OwnerUserID: carol, TeamIDs: carolTeams}); err != nil || len(ids) != 1 || ids[0] != thTeamOpen {
			t.Fatalf("ListThreadIDs(carol) = %v, %v, want [%d]", ids, err, thTeamOpen)
		}
		daveTeams, _ := msgRepo.ListUserTeamIDs(ctx, daveGuest)
		if ids, err := msgRepo.ListThreadIDs(ctx, domain.ThreadFilter{OwnerUserID: daveGuest, TeamIDs: daveTeams}); err != nil || len(ids) != 0 {
			t.Fatalf("ListThreadIDs(daveGuest) = %v, %v, want empty", ids, err)
		}

		// ListMyRequests: Bob (non-member admin, not participating in thTeamOpen) sees 0.
		if reqs, total, err := msgRepo.ListMyRequests(ctx, domain.MyRequestFilter{
			AgentID: bobAgent, SessionID: &bobSess, OwnerUserID: bobAdmin, TeamIDs: bobTeams, State: "open",
		}); err != nil || total != 0 || len(reqs) != 0 {
			t.Fatalf("ListMyRequests(bobAdmin) = (%d, %d, %v), want empty", len(reqs), total, err)
		}

		// FilterVisibleOpenThreads: Bob sees none; Carol sees thTeamOpen; Dave sees none.
		allTIDs := []int64{thPersonal, thTeamOpen, thTeamParts}
		if vis, err := msgRepo.FilterVisibleOpenThreads(ctx, allTIDs, bobAdmin); err != nil || len(vis) != 0 {
			t.Fatalf("FilterVisibleOpenThreads(bobAdmin) = %v, %v, want empty", vis, err)
		}
		if vis, err := msgRepo.FilterVisibleOpenThreads(ctx, allTIDs, carol); err != nil || len(vis) != 1 || vis[0] != thTeamOpen {
			t.Fatalf("FilterVisibleOpenThreads(carol) = %v, %v, want [%d]", vis, err, thTeamOpen)
		}
		if vis, err := msgRepo.FilterVisibleOpenThreads(ctx, allTIDs, daveGuest); err != nil || len(vis) != 0 {
			t.Fatalf("FilterVisibleOpenThreads(daveGuest) = %v, %v, want empty", vis, err)
		}

		// UI post recipient lookup: Bob cannot resolve Alice's session code or agent@machine.
		if _, _, err := msgRepo.FindSessionRecipient(ctx, "aliv1", bobAdmin); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("FindSessionRecipient(bobAdmin -> alice) = %v, want ErrNotFound", err)
		}
		if _, err := msgRepo.FindAgentRecipient(ctx, "alice-dev", "alice-box", bobAdmin); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("FindAgentRecipient(bobAdmin -> alice) = %v, want ErrNotFound", err)
		}
		if ag, sid, err := msgRepo.FindSessionRecipient(ctx, "aliv1", alice); err != nil || ag != aliceAgent || sid != aliceSess {
			t.Fatalf("FindSessionRecipient(alice -> own) = (%d, %d, %v)", ag, sid, err)
		}
	})

	t.Run("sessions activity and pulse scope", func(t *testing.T) {
		// Bob sees only his own session; Carol sees Alice's session via shared open team thread; Dave sees none.
		bobAct, err := sessRepo.ListVisibleActivitySessions(ctx, bobAdmin, "")
		if err != nil || len(bobAct) != 1 || bobAct[0].SessionID != bobSess {
			t.Fatalf("ListVisibleActivitySessions(bobAdmin) = %+v, %v", bobAct, err)
		}
		carolAct, err := sessRepo.ListVisibleActivitySessions(ctx, carol, "")
		if err != nil || len(carolAct) != 1 || carolAct[0].SessionID != aliceSess {
			t.Fatalf("ListVisibleActivitySessions(carol) = %+v, %v", carolAct, err)
		}
		daveAct, err := sessRepo.ListVisibleActivitySessions(ctx, daveGuest, "")
		if err != nil || len(daveAct) != 0 {
			t.Fatalf("ListVisibleActivitySessions(daveGuest) = %+v, %v, want empty", daveAct, err)
		}

		// Last messages: Bob does not see Alice's messages in Alice's threads.
		if lm, err := sessRepo.ListSessionLastMessages(ctx, []int64{aliceSess, bobSess}, bobAdmin); err != nil || len(lm) != 0 {
			t.Fatalf("ListSessionLastMessages(bobAdmin) = %v, %v, want empty", lm, err)
		}
		if lm, err := sessRepo.ListSessionLastMessages(ctx, []int64{aliceSess}, carol); err != nil || len(lm) != 1 {
			t.Fatalf("ListSessionLastMessages(carol) = %v, %v, want 1", lm, err)
		}

		// Pulse queries: Bob sees only Bob's agent/sessions/ancestors.
		if ags, err := sessRepo.ListPulseAgents(ctx, bobAdmin, 0); err != nil || len(ags) != 1 || ags[0].ID != bobAgent {
			t.Fatalf("ListPulseAgents(bobAdmin) = %+v, %v", ags, err)
		}
		if pairs, err := sessRepo.ListPulseAgentThreadPairs(ctx, []int64{aliceAgent, bobAgent}, bobAdmin); err != nil || len(pairs) != 0 {
			t.Fatalf("ListPulseAgentThreadPairs(bobAdmin) = %+v, %v, want empty", pairs, err)
		}
		if ended, err := sessRepo.ListPulseEndedSessionPairs(ctx, []int64{aliceAgent, bobAgent}, bobAdmin); err != nil || len(ended) != 0 {
			t.Fatalf("ListPulseEndedSessionPairs(bobAdmin) = %+v, %v, want empty", ended, err)
		}
		if open, err := sessRepo.ListPulseOpenSessions(ctx, []int64{aliceAgent, bobAgent}, bobAdmin, 0); err != nil || len(open) != 1 || open[0].SessionID != bobSess {
			t.Fatalf("ListPulseOpenSessions(bobAdmin) = %+v, %v", open, err)
		}
		if anc, err := sessRepo.ListPulseSessionAncestors(ctx, []int64{aliceSess, bobSess}, bobAdmin); err != nil || len(anc) != 1 || anc[0].SessionID != bobSess {
			t.Fatalf("ListPulseSessionAncestors(bobAdmin) = %+v, %v", anc, err)
		}
		// Carol (team member on shared open thread) sees Alice's open session but NOT Alice's ended session pairs.
		if open, err := sessRepo.ListPulseOpenSessions(ctx, []int64{aliceAgent}, carol, 0); err != nil || len(open) != 1 || open[0].SessionID != aliceSess {
			t.Fatalf("ListPulseOpenSessions(carol) = %+v, %v", open, err)
		}
		if ended, err := sessRepo.ListPulseEndedSessionPairs(ctx, []int64{aliceAgent}, carol); err != nil || len(ended) != 0 {
			t.Fatalf("ListPulseEndedSessionPairs(carol) = %+v, %v, want empty", ended, err)
		}
	})

	t.Run("machines, subscriptions, quotas, marks, and project machines", func(t *testing.T) {
		if m, err := machRepo.ListOverviewMachines(ctx, bobAdmin); err != nil || len(m) != 1 || m[0].ID != bobMach {
			t.Fatalf("ListOverviewMachines(bobAdmin) = %+v, %v", m, err)
		}
		if a, err := machRepo.ListOverviewToolAccounts(ctx, bobAdmin); err != nil || len(a) != 1 || a[0].ID != bobAcc {
			t.Fatalf("ListOverviewToolAccounts(bobAdmin) = %+v, %v", a, err)
		}
		if c, err := machRepo.ListOverviewToolAccountChoices(ctx, bobAdmin); err != nil || len(c) != 1 || c[0].ToolAccountID != bobAcc {
			t.Fatalf("ListOverviewToolAccountChoices(bobAdmin) = %+v, %v", c, err)
		}
		if q, err := machRepo.ListOverviewQuotas(ctx, bobAdmin); err != nil || len(q) != 1 || q[0].ToolAccountID != bobAcc {
			t.Fatalf("ListOverviewQuotas(bobAdmin) = %+v, %v", q, err)
		}
		if al, err := machRepo.ListOverviewToolAccountAliases(ctx, bobAdmin); err != nil || len(al) != 1 || al[0].ToolAccountID != bobAcc {
			t.Fatalf("ListOverviewToolAccountAliases(bobAdmin) = %+v, %v", al, err)
		}
		if marks, err := uiRepo.LoadAccountMarks(ctx, bobAdmin); err != nil || len(marks) != 1 || marks[bobAcc].ZDR != domain.ZDRMarkYes {
			t.Fatalf("LoadAccountMarks(bobAdmin) = %+v, %v", marks, err)
		}
		if pm, err := projRepo.ListProjectMachines(ctx, bobAdmin); err != nil || len(pm) != 1 || pm[0].ID != bobMach {
			t.Fatalf("ListProjectMachines(bobAdmin) = %+v, %v", pm, err)
		}
	})

	t.Run("activity journal keeps own entries plus unowned server entries for admin", func(t *testing.T) {
		aliceActs, err := uiRepo.ListActivity(ctx, alice, uiports.UIActivityFilter{Limit: 50, IncludeServerEntries: false})
		if err != nil {
			t.Fatalf("ListActivity(alice): %v", err)
		}
		if len(aliceActs) != 1 || aliceActs[0].Action != "alice.action" {
			t.Fatalf("ListActivity(alice) = %+v, want only alice.action", aliceActs)
		}

		bobActs, err := uiRepo.ListActivity(ctx, bobAdmin, uiports.UIActivityFilter{Limit: 50, IncludeServerEntries: true})
		if err != nil {
			t.Fatalf("ListActivity(bobAdmin): %v", err)
		}
		seen := make(map[string]bool, len(bobActs))
		for _, e := range bobActs {
			seen[e.Action] = true
		}
		if !seen["bob.action"] || !seen["server.maintenance"] || seen["alice.action"] || seen["alice.agent_action"] {
			t.Fatalf("ListActivity(bobAdmin) actions = %v, want {bob.action, server.maintenance} only", seen)
		}
	})

	t.Run("admin command and guardrail cards keep installation totals and own agents only", func(t *testing.T) {
		cmdWin, err := cmdRepo.QueryCommandUsage(ctx, 7, domain.CommandUsageSince(now, 7), bobAdmin)
		if err != nil {
			t.Fatalf("QueryCommandUsage(bobAdmin): %v", err)
		}
		if cmdWin.Totals.Uses != 8 {
			t.Fatalf("command totals = %+v, want 8 (installation total)", cmdWin.Totals)
		}
		if len(cmdWin.ByAgent) != 1 || cmdWin.ByAgent[0].AgentID != bobAgent || cmdWin.ByAgent[0].Uses != 3 {
			t.Fatalf("command by_agent(bobAdmin) = %+v, want only bob's agent", cmdWin.ByAgent)
		}

		condWin, err := condRepo.QueryConductWindow(ctx, 7, now.AddDate(0, 0, -7), bobAdmin, 30)
		if err != nil {
			t.Fatalf("QueryConductWindow(bobAdmin): %v", err)
		}
		if condWin.Totals.Reminded != 1 || condWin.Totals.Blocked != 1 {
			t.Fatalf("conduct totals = %+v, want reminded=1 blocked=1 (installation total)", condWin.Totals)
		}
		if len(condWin.ByAgent) != 1 || condWin.ByAgent[0].AgentID != bobAgent {
			t.Fatalf("conduct by_agent(bobAdmin) = %+v, want only bob's agent", condWin.ByAgent)
		}
	})
}
