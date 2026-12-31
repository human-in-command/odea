package postgres_test

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/reqcache"
	"odea/server/internal/testpg"
)

// legacyUIOverviewSessionsSQL is the sessions query of GET /ui/overview before agora#84
// (correlated EXISTS on messages for every session row), kept to prove the new query
// returns the same rows.
func legacyUIOverviewSessionsSQL() string {
	return `
			SELECT s.id, a.id, m.id, COALESCE(m.owner_user_id, 0), COALESCE(NULLIF(ou.display_name, ''), ou.login, ''),
			       s.code, COALESCE(s.role, ''),
			       CASE WHEN a.agent_type = 'human' THEN a.name || '@odea' ELSE a.name || '@' || m.name END,
			       a.name,
			       ` + postgres.ExportUISessionRepoSQLExpr("'aucun'") + `, a.agent_type, s.started_at, s.ended_at, s.last_seen_at,
			       s.wake_mode, s.model, s.reasoning, s.delivery_blocked,
			       sd.deliverer, sd.renewed_at, sd.heartbeat_at,
			       sm.context_used, sm.context_max, sm.nature, sm.metric_state, sm.metric_reason, sm.measured_at, sm.measured_for,
			       s.relaunch_of, m.name, s.tool_account_id, COALESCE(ta.provider, ''), COALESCE(ta.label, ''),
			       FALSE, NULL::timestamptz, NULL::text, NULL::bigint, NULL::text, NULL::text, 0::bigint, '',
			       COALESCE(ta.type, ''), COALESCE(s.prompt_cache_ttl, ''), 0::bigint, 0::bigint
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
			LEFT JOIN users ou ON ou.id = m.owner_user_id
			LEFT JOIN session_deliverers sd ON sd.session_id = s.id
			LEFT JOIN session_metrics sm ON sm.session_id = s.id
			WHERE (
			    (s.ended_at IS NULL AND (
			        s.last_seen_at >= $3
			        OR sd.heartbeat_at >= $3
			        OR EXISTS (
			            SELECT 1 FROM messages msg
			            WHERE msg.author_session = s.id
			              AND msg.kind <> 'system'
			              AND msg.deleted_at IS NULL
			              AND msg.archived_at IS NULL
			              AND ($5::boolean OR msg.created_at >= $4)
			        )
			    ))
			    OR (s.ended_at IS NOT NULL AND EXISTS (
			        SELECT 1 FROM messages msg
			        WHERE msg.author_session = s.id
			          AND msg.kind <> 'system'
			          AND msg.deleted_at IS NULL
			          AND msg.archived_at IS NULL
			          AND ($5::boolean OR msg.created_at >= $4)
			    ))
			  )
			  AND (
			    m.owner_user_id = $1
			    OR EXISTS (
			      SELECT 1
			      FROM thread_participants tp
			      JOIN threads t ON t.id = tp.thread_id
			      WHERE tp.session_id = s.id
			        AND (t.state = 'open' OR $5::boolean OR t.last_activity_at >= $4)
			        AND ` + postgres.ExportUIUserSeesThreadSQL + `
			    )
			    OR EXISTS (
			      SELECT 1
			      FROM availabilities av
			      JOIN teams team ON team.id = av.team_id
			      JOIN team_members tm ON tm.team_id = team.id AND tm.user_id = $1
			      LEFT JOIN memberships mb ON mb.organization_id = team.organization_id AND mb.user_id = tm.user_id
			      WHERE av.liaison_session_id = s.id
			        AND av.revoked_at IS NULL
			        AND (av.expires_at IS NULL OR av.expires_at > $2)
			        AND COALESCE(mb.role, 'member') <> 'guest'
			    )
			  )
			ORDER BY s.id ASC
`
}

func TestUIOverviewSessionsSQLMatchesLegacy(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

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
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	me := one(`INSERT INTO users (login, display_name, email, state) VALUES ('me-user', 'Me', 'me@example.test', 'active') RETURNING id`)
	other := one(`INSERT INTO users (login, display_name, email, state) VALUES ('other-user', 'Other', 'other@example.test', 'active') RETURNING id`)
	myMachine := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('my-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, me, now)
	theirMachine := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('their-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, other, now)
	agent := func(machine int64, name string) int64 {
		return one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'claude', 'repo', $3, $3) RETURNING id`, machine, name, now)
	}
	myAgent, theirAgent := agent(myMachine, "my-agent"), agent(theirMachine, "their-agent")
	session := func(code string, agentID int64, lastSeen time.Time, ended bool) int64 {
		id := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, $2, 'acp', 'poll', $3, $4) RETURNING id`, agentID, code, now.Add(-48*time.Hour), lastSeen)
		if ended {
			exec(`UPDATE sessions SET ended_at = $2, end_reason = 'detached' WHERE id = $1`, id, now.Add(-2*time.Hour))
		}
		return id
	}
	old := now.Add(-5 * time.Hour)
	sOpenFresh := session("cccca", myAgent, now, false)
	sOpenOld := session("cccce", myAgent, old, false)
	sOpenOldMsg := session("ccccf", myAgent, old, false)
	sEndedMsg := session("ccccg", myAgent, old, true)
	sEndedNoMsg := session("ccccj", myAgent, old, true)
	sEndedFresh := session("ccccm", myAgent, now, true)
	sOpenOutOfWindow := session("ccccn", myAgent, old, false)
	sOpenDeletedMsg := session("ccccp", myAgent, old, false)
	sForeign := session("ccccq", theirAgent, now, false)
	sForeignShared := session("ccccr", theirAgent, now, false)

	thread := one(`INSERT INTO threads (subject, created_by, state, scope, owner_user_id, created_at, last_activity_at)
	               VALUES ('overview thread', $1, 'open', 'personal', $2, $3, $3) RETURNING id`, myAgent, me, now)
	message := func(sessionID, agentID int64, created time.Time, deleted bool) {
		id := one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		           VALUES ($1, $2, 'message', $3, $4, 'hello', $5) RETURNING id`, thread, me, agentID, sessionID, created)
		if deleted {
			exec(`UPDATE messages SET deleted_at = $2, deleted_reason = 'test' WHERE id = $1`, id, created)
		}
	}
	message(sOpenOldMsg, myAgent, now.Add(-time.Hour), false)
	message(sEndedMsg, myAgent, now.Add(-time.Hour), false)
	message(sOpenOutOfWindow, myAgent, now.Add(-10*time.Hour), false)
	message(sOpenDeletedMsg, myAgent, now.Add(-time.Hour), true)
	// A foreign session is visible when it participates in a thread the user sees.
	exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, thread, theirAgent, sForeignShared)
	exec(`INSERT INTO session_metrics (session_id, context_used, context_max, nature, metric_state, measured_at) VALUES ($1, 1000, 200000, 'fill', 'ok', $2)`, sOpenFresh, now)

	query := func(sql string, allTime bool) [][]any {
		t.Helper()
		rows, err := pool.Query(ctx, sql, me, now, now.Add(-30*time.Minute), now.Add(-3*time.Hour), allTime)
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		defer rows.Close()
		var out [][]any
		for rows.Next() {
			vals, err := rows.Values()
			if err != nil {
				t.Fatalf("values: %v", err)
			}
			out = append(out, vals)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("rows: %v", err)
		}
		return out
	}
	ids := func(rows [][]any) []int64 {
		var out []int64
		for _, r := range rows {
			out = append(out, r[0].(int64))
		}
		return out
	}

	for _, tc := range []struct {
		name    string
		allTime bool
		want    []int64
	}{
		{"window", false, []int64{sOpenFresh, sOpenOldMsg, sEndedMsg, sForeignShared}},
		{"all time", true, []int64{sOpenFresh, sOpenOldMsg, sEndedMsg, sOpenOutOfWindow, sForeignShared}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := query(postgres.ExportUIOverviewSessionsSQL(), tc.allTime)
			for idx, row := range got {
				handle := domain.FormatAgentHandle(row[7].(string), row[28].(string), row[9].(string) == domain.AgentTypeHuman)
				got[idx] = slices.Insert(row, 7, any(handle))
			}
			want := query(legacyUIOverviewSessionsSQL(), tc.allTime)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("rows differ from the legacy query\n new:    %v\n legacy: %v", got, want)
			}
			gotIDs := ids(got)
			slices.Sort(gotIDs)
			wantIDs := slices.Clone(tc.want)
			slices.Sort(wantIDs)
			if !slices.Equal(gotIDs, wantIDs) {
				t.Fatalf("session ids = %v, want %v (excluded on purpose: %v)", gotIDs, wantIDs,
					[]int64{sOpenOld, sEndedNoMsg, sEndedFresh, sOpenDeletedMsg, sForeign})
			}
		})
	}
}

func TestUIOverviewSessionsBundleParityAndQueryCount(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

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
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	me := one(`INSERT INTO users (login, display_name, email, state) VALUES ('bundle-me', 'Bundle Me', 'bundle-me@example.test', 'active') RETURNING id`)
	other := one(`INSERT INTO users (login, display_name, email, state) VALUES ('bundle-other', 'Bundle Other', 'bundle-other@example.test', 'active') RETURNING id`)
	myMach := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('b-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, me, now)
	otherMach := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('o-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, other, now)

	myAgent := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'claude', 'claude-code', 'odea', $2, $2) RETURNING id`, myMach, now)
	otherAgent := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'codex', 'codex', 'secret', $2, $2) RETURNING id`, otherMach, now)

	spaceWork := one(`INSERT INTO spaces (owner_user_id, key, label, is_default, created_at) VALUES ($1, 'work', 'Work', FALSE, $2) RETURNING id`, me, now)
	myRepo := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version, created_at, updated_at) VALUES ($1, 'git.example.test/me/odea', 'odea', 1, $2, $2) RETURNING id`, me, now)
	exec(`INSERT INTO repository_spaces (repository_id, space_id) VALUES ($1, $2)`, myRepo, spaceWork)
	otherRepo := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version, created_at, updated_at) VALUES ($1, 'git.example.test/other/secret', 'secret', 1, $2, $2) RETURNING id`, other, now)
	exec(`INSERT INTO repository_sheet_versions (repository_id, version, title, author_kind, author_label, created_at) VALUES ($1, 1, 'Secret Sheet', 'human', 'other@odea', $2)`, otherRepo, now)

	taID := one(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier) VALUES ($1, 'anthropic', 'Claude Sub', 'subscription', 'bundle-ta-1', 'paid') RETURNING id`, me)
	exec(`INSERT INTO tool_account_choices (tool_account_id, kind, state, switches_sessions, decided_at, decided_by) VALUES ($1, 'suspended', 'confirmed', TRUE, $2, 'bundle-test')`, taID, now)
	instID := one(`INSERT INTO installations (machine_id, tool, capabilities) VALUES ($1, 'claude-code', '{"models":[{"id":"claude-opus-4-6","context_window":200000}]}'::jsonb) RETURNING id`, myMach)
	exec(`INSERT INTO installation_accounts (installation_id, tool_account_id, is_default, models) VALUES ($1, $2, TRUE, '[{"id":"claude-opus-4-6","context_window":200000}]'::jsonb)`, instID, taID)
	exec(`INSERT INTO tool_connections (machine_id, tool, state, reason, since, updated_at) VALUES ($1, 'claude-code', 'disconnected', 'auth', $2, $2)`, myMach, now)
	exec(`INSERT INTO user_level_overrides (owner_user_id, tool, provider, model_id, rank, updated_at) VALUES ($1, 'claude-code', 'anthropic', 'claude-retired-model', 0, $2)`, me, now)
	exec(`INSERT INTO user_level_model_choices (owner_user_id, tool, provider, level_rank, model_id, updated_at) VALUES ($1, 'claude-code', 'anthropic', 40, 'claude-opus-4-6', $2)`, me, now)

	old := now.Add(-6 * time.Hour)
	launcher := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'lnch1', 'claude-code', 'push', $2, $3) RETURNING id`, myAgent, old, now)
	pred := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, ended_at, end_reason, last_seen_at) VALUES ($1, 'pred1', 'claude-code', 'push', $2, $2, 'handoff', $2) RETURNING id`, myAgent, old)
	head := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, model, reasoning, relaunch_of, tool_account_id, installation_id, repository_id, started_at, last_seen_at)
	             VALUES ($1, 'head1', 'claude-code', 'push', 'claude-opus-4-6', 'high', $2, $3, $4, $5, $6, $7) RETURNING id`, myAgent, pred, taID, instID, myRepo, now.Add(-time.Hour), now)
	spawnAct := one(`INSERT INTO actions (type, target_session_id, requester_kind, requester_session_id, requester_handle, depth, state, parameters, requested_at)
	                 VALUES ('odea/host.session.spawn', $1, 'agent', $2, 'claude@b-box', 1, 'done', '{"level":"expert","rank":40}'::jsonb, $3) RETURNING id`, head, launcher, now)
	exec(`UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, head, spawnAct)
	exec(`UPDATE sessions SET prompt_cache_ttl = '5m' WHERE id = $1`, head)

	hib := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, ended_at, end_reason, last_seen_at) VALUES ($1, 'hib01', 'claude-code', 'push', $2, $2, 'hibernated', $2) RETURNING id`, myAgent, old)
	exec(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, handoff_note, reason, requested_at, deposited_at, trigger_kind) VALUES ($1, $2, 'hibernated', 'operator', 'bundle@odea', $3, 'paused', 'idle', $4, $4, 'hibernate')`, hib, myAgent, me, old)

	foreignSess := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, repository_id, started_at, last_seen_at) VALUES ($1, 'for01', 'codex', 'push', $2, $3, $3) RETURNING id`, otherAgent, otherRepo, now)
	th := one(`INSERT INTO threads (subject, created_by, state, scope, owner_user_id, created_at, last_activity_at) VALUES ('shared', $1, 'open', 'personal', $2, $3, $3) RETURNING id`, myAgent, me, now)
	exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, th, otherAgent, foreignSess)
	exec(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at) VALUES ($1, $2, 'message', $3, $4, 'hi', $5)`, th, me, myAgent, head, now.Add(-2*time.Minute))
	exec(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at) VALUES ($1, $2, 'message', $3, $4, 'yo', $5)`, th, me, otherAgent, foreignSess, now.Add(-time.Minute))

	workStart := domain.OverviewWorkWindowStart(now, 6)
	exec(`INSERT INTO activity_minutes (session_id, minute, working_seconds, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, requests)
	      VALUES ($1, $3, 45, 0, 0, 0, 0, 0), ($2, $3, 15, 0, 0, 0, 0, 0)`, head, pred, workStart.Add(5*time.Minute))
	exec(`INSERT INTO activity_minutes (session_id, minute, working_seconds, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cache_write_5m_tokens, cache_write_1h_tokens, requests)
	      VALUES ($1, $3, 0, 0, 0, 0, 100, 0, 100, 0), ($1, $4, 0, 0, 0, 0, 50, 50, 0, 0), ($2, $5, 0, 0, 0, 0, 10, 10, 0, 0)`,
		head, foreignSess, workStart.Add(6*time.Minute), workStart.Add(7*time.Minute), workStart.Add(-time.Minute))

	uiRepo := postgres.NewUIRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)

	presenceCut := now.Add(-30 * time.Minute)
	windowStart := now.Add(-3 * time.Hour)
	recentCut := now.Add(-10 * time.Minute)

	legCtx, legCounter := dbtrace.WithCounter(reqcache.WithSessionExtras(reqcache.WithProjectIndexes(ctx)))
	legRows, err := uiRepo.ListOverviewSessions(legCtx, me, now, presenceCut, windowStart, false)
	if err != nil {
		t.Fatalf("legacy ListOverviewSessions: %v", err)
	}
	var legSIDs, legOwnedMach, legLiveMach, legLiveSIDs, legForeignAgents []int64
	legForeignByAgent := make(map[int64]int64)
	for _, r := range legRows {
		legSIDs = append(legSIDs, r.ID)
		if r.OwnerUserID == me && r.MachineID > 0 && !slices.Contains(legOwnedMach, r.MachineID) {
			legOwnedMach = append(legOwnedMach, r.MachineID)
		}
		if r.EndedAt == nil || r.Hibernated {
			legLiveSIDs = append(legLiveSIDs, r.ID)
			if r.MachineID > 0 && !slices.Contains(legLiveMach, r.MachineID) {
				legLiveMach = append(legLiveMach, r.MachineID)
			}
		}
		if r.OwnerUserID != me && r.AgentID > 0 {
			legForeignAgents = append(legForeignAgents, r.AgentID)
			legForeignByAgent[r.AgentID] = r.ID
		}
	}
	legModels, _ := sessRepo.ListInstallationsDeclaredModels(legCtx, legOwnedMach)
	legOutages, _ := sessRepo.ListActiveToolOutages(legCtx, legLiveMach)
	legDelivery, _ := orchRepo.GetDeliverySessionStates(legCtx, legLiveSIDs)
	legAnc, _ := uiRepo.ListOverviewSessionAncestors(legCtx, []int64{pred})
	legLauncher, _ := uiRepo.ListOverviewLauncherNodes(legCtx, legSIDs)
	legWork, _ := uiRepo.ListOverviewSessionWorkBuckets(legCtx, []int64{launcher, head, pred, hib, foreignSess}, workStart, 6)
	legCounts, _ := uiRepo.ListOverviewSessionThreadCounts(legCtx, me, legSIDs, windowStart, recentCut, false)
	legForeignNames := msgRepo.ResolvePublicAgentNames(legCtx, legForeignAgents, legForeignByAgent)
	legOv, _ := orchRepo.ListUserLevelOverridesByOwners(legCtx, []int64{me})
	legCh, _ := orchRepo.ListUserLevelModelChoicesByOwners(legCtx, []int64{me})
	legIdx, err := uiRepo.LoadProjectIndex(legCtx, me)
	if err != nil {
		t.Fatalf("legacy LoadProjectIndex: %v", err)
	}
	_ = legAnc
	_ = legLauncher
	_ = legIdx

	bCtx := reqcache.WithSessionExtras(reqcache.WithProjectIndexes(ctx))
	bCtx, bCounter := dbtrace.WithCounter(bCtx)
	bundle, err := uiRepo.LoadOverviewSessionsBundle(bCtx, uiports.UIOverviewSessionsBundleRequest{
		UserID:          me,
		Now:             now,
		PresenceCut:     presenceCut,
		WindowStart:     windowStart,
		RecentCutoff:    recentCut,
		AllTime:         false,
		WorkWindowStart: workStart,
		WorkBuckets:     6,
	})
	if err != nil {
		t.Fatalf("LoadOverviewSessionsBundle: %v", err)
	}
	if bCounter.Count() != 1 {
		t.Fatalf("LoadOverviewSessionsBundle issued %d queries, want 1 (legacy issued %d)", bCounter.Count(), legCounter.Count())
	}
	if bCounter.Count() >= legCounter.Count() {
		t.Fatalf("expected bundle (%d) < legacy (%d)", bCounter.Count(), legCounter.Count())
	}
	if !reflect.DeepEqual(bundle.Sessions, legRows) {
		t.Fatalf("sessions mismatch:\n bundle: %+v\n legacy: %+v", bundle.Sessions, legRows)
	}
	wantWrites := map[int64][2]int64{head: {50, 0}, foreignSess: {0, 0}}
	for _, row := range bundle.Sessions {
		if want, ok := wantWrites[row.ID]; ok && (row.LastCacheWrite5m != want[0] || row.LastCacheWrite1h != want[1]) {
			t.Fatalf("session %d last cache writes = %d/%d, want %v", row.ID, row.LastCacheWrite5m, row.LastCacheWrite1h, want)
		}
		if row.ID == head && row.AccountType != domain.ToolAccountTypeSubscription {
			t.Fatalf("head account type = %q", row.AccountType)
		}
	}
	if !reflect.DeepEqual(bundle.ThreadCounts, legCounts) {
		t.Fatalf("thread counts mismatch:\n bundle: %+v\n legacy: %+v", bundle.ThreadCounts, legCounts)
	}
	if len(bundle.WorkBuckets) != len(legWork) {
		t.Fatalf("work buckets len = %d, want %d", len(bundle.WorkBuckets), len(legWork))
	}
	if len(bundle.DeclaredModels) != len(legModels) || len(bundle.ToolOutages) != len(legOutages) {
		t.Fatalf("models/outages mismatch: models=%d/%d outages=%d/%d", len(bundle.DeclaredModels), len(legModels), len(bundle.ToolOutages), len(legOutages))
	}
	if !reflect.DeepEqual(bundle.LevelOverrides, legOv) || !reflect.DeepEqual(bundle.LevelChoices, legCh) {
		t.Fatalf("levels mismatch: ov=%+v/%+v ch=%+v/%+v", bundle.LevelOverrides, legOv, bundle.LevelChoices, legCh)
	}
	if !reflect.DeepEqual(bundle.ForeignPublicNames, legForeignNames) {
		t.Fatalf("foreign names mismatch: bundle=%+v legacy=%+v", bundle.ForeignPublicNames, legForeignNames)
	}
	if !bundle.DeliveryStates[head].Suspended || !legDelivery[head].Suspended {
		t.Fatalf("expected suspended delivery state on head: bundle=%+v legacy=%+v", bundle.DeliveryStates[head], legDelivery[head])
	}
	beforeWarm := bCounter.Count()
	if _, err := uiRepo.LoadProjectIndex(bCtx, me); err != nil {
		t.Fatalf("warmed LoadProjectIndex: %v", err)
	}
	if _, err := uiRepo.ListOverviewSessionExtras(bCtx, legSIDs); err != nil {
		t.Fatalf("warmed ListOverviewSessionExtras: %v", err)
	}
	if bCounter.Count() != beforeWarm {
		t.Fatalf("warmed caches issued %d extra queries, want 0", bCounter.Count()-beforeWarm)
	}
}
