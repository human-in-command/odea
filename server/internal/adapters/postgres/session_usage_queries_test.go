package postgres_test

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/server/internal/testpg"

	"github.com/jackc/pgx/v5/pgxpool"
)

const legacySessionLineageEdgesSQL = `
	WITH RECURSIVE chain(id) AS (
		SELECT unnest($2::bigint[])
		UNION
		SELECT CASE WHEN h.session_id = c.id THEN h.successor_session_id ELSE h.session_id END
		FROM chain c
		JOIN handoffs h ON (h.session_id = c.id OR h.successor_session_id = c.id)
		WHERE h.owner_user_id = $1 AND h.state = 'done'
		  AND h.successor_session_id IS NOT NULL AND h.trigger_kind <> 'hibernate'
	)
	SELECT h.session_id, h.successor_session_id, h.trigger_kind, h.requested_at, h.done_at
	FROM handoffs h
	WHERE h.owner_user_id = $1 AND h.state = 'done'
	  AND h.successor_session_id IS NOT NULL AND h.trigger_kind <> 'hibernate'
	  AND h.done_at IS NOT NULL
	  AND h.session_id IN (SELECT id FROM chain)
	  AND h.successor_session_id IN (SELECT id FROM chain)
	ORDER BY h.done_at, h.id
`

const legacySessionSpawnActionsSQL = `
	SELECT s.id, a.result, a.requester_handle, a.origin_thread_id, a.parameters
	FROM sessions s
	JOIN actions a ON a.id = s.spawn_action_id
	               OR (s.spawn_action_id IS NULL AND a.target_session_id = s.id)
	WHERE s.id = ANY($1::bigint[])
	  AND a.type = 'odea/host.session.spawn'
	ORDER BY s.id ASC, a.id ASC
`

func TestUsageQueriesMatchLegacyWithoutOR(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	seedID := func(query string, args ...any) int64 {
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

	userID := seedID(`INSERT INTO users (login, display_name, email, state) VALUES ('uq-owner', 'UQ Owner', 'uq@example.test', 'active') RETURNING id`)
	otherUserID := seedID(`INSERT INTO users (login, display_name, email, state) VALUES ('uq-other', 'UQ Other', 'uq-other@example.test', 'active') RETURNING id`)
	machID := seedID(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('uq-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
	otherMachID := seedID(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('uq-other-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, otherUserID, now)
	agentID := seedID(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'uq-agent', 'claude-code', 'repo-uq', $2, $2) RETURNING id`, machID, now)
	otherAgentID := seedID(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'uq-other-agent', 'claude-code', 'repo-uq', $2, $2) RETURNING id`, otherMachID, now)
	accID := seedID(`INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier) VALUES ($1, 'anthropic', 'Claude', 'subscription', 'uq-k1', 'paid') RETURNING id`, userID)

	newSession := func(agID int64, code string, offset time.Duration) int64 {
		ts := now.Add(offset)
		return seedID(`
			INSERT INTO sessions (agent_id, code, adapter, wake_mode, tool_account_id, model, started_at, last_seen_at)
			VALUES ($1, $2, 'claude-code', 'push', $3, 'claude-sonnet-5-5', $4, $4) RETURNING id
		`, agID, code, accID, ts)
	}

	// Chained handoffs: s1 -> s2 -> s3 -> s4, plus ignored hibernate and abandoned edges.
	s1 := newSession(agentID, "uq001", -4*time.Hour)
	s2 := newSession(agentID, "uq002", -3*time.Hour)
	s3 := newSession(agentID, "uq003", -2*time.Hour)
	s4 := newSession(agentID, "uq004", -1*time.Hour)
	sHibernate := newSession(agentID, "uq005", -30*time.Minute)
	sAbandoned := newSession(agentID, "uq006", -20*time.Minute)

	// Cycles: 3-node cycle (c1 -> c2 -> c3 -> c1) and self-loop (c4 -> c4).
	c1 := newSession(agentID, "uq007", -5*time.Hour)
	c2 := newSession(agentID, "uq008", -4*time.Hour)
	c3 := newSession(agentID, "uq009", -3*time.Hour)
	c4 := newSession(agentID, "uq010", -2*time.Hour)

	// Session without a launch or handoffs, plus legacy fallback and direct spawn sessions.
	sNoLaunch := newSession(agentID, "uq011", -10*time.Minute)
	sNullFallback := newSession(agentID, "uq012", -15*time.Minute)
	sNonSpawnAction := newSession(agentID, "uq013", -12*time.Minute)
	sOtherOwner := newSession(otherAgentID, "uq014", -1*time.Hour)

	seedDoneHandoff := func(owner, pred, succ int64, trigger string, at time.Time) {
		exec(`
			INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, handoff_note, successor_session_id, trigger_kind, requested_at, done_at)
			VALUES ($1, $2, 'done', 'agent', 'uq-agent@uq-box', $3, 'handoff', $4, $5, $6, $7)
		`, pred, agentID, owner, succ, trigger, at, at.Add(time.Minute))
	}

	seedDoneHandoff(userID, s1, s2, "manual", now.Add(-3*time.Hour))
	seedDoneHandoff(userID, s2, s3, "auto", now.Add(-2*time.Hour))
	seedDoneHandoff(userID, s3, s4, "manual", now.Add(-1*time.Hour))
	seedDoneHandoff(userID, s4, sHibernate, "hibernate", now.Add(-30*time.Minute))
	exec(`
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, successor_session_id, trigger_kind, requested_at, abandoned_at)
		VALUES ($1, $2, 'abandoned', 'agent', 'uq-agent@uq-box', $3, $4, 'manual', $5, $5)
	`, s4, agentID, userID, sAbandoned, now.Add(-20*time.Minute))

	seedDoneHandoff(userID, c1, c2, "manual", now.Add(-5*time.Hour))
	seedDoneHandoff(userID, c2, c3, "auto", now.Add(-4*time.Hour))
	seedDoneHandoff(userID, c3, c1, "manual", now.Add(-3*time.Hour))
	seedDoneHandoff(userID, c4, c4, "manual", now.Add(-2*time.Hour))

	// Other owner's handoff touching s4 must not be traversed for userID.
	seedDoneHandoff(otherUserID, s4, sOtherOwner, "manual", now.Add(-5*time.Minute))

	// Spawn actions: direct spawn_action_id, non-spawn type, and NULL fallback.
	actDirect := seedID(`
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, result, result_session_id, requested_at)
		VALUES ('odea/host.session.spawn', $1, 'operator', 'coord@uq-box', 1, 'done', '{"level":"advanced"}'::jsonb, $2::jsonb, $1, $3) RETURNING id
	`, s1, fmt.Sprintf(`{"session_id":%d}`, s1), now.Add(-4*time.Hour))
	exec(`UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, s1, actDirect)

	actSecond := seedID(`
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ('odea/host.session.spawn', $1, 'operator', 'coord@uq-box', 1, 'done', '{"level":"basic"}'::jsonb, $2) RETURNING id
	`, s2, now.Add(-3*time.Hour))
	exec(`UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, s2, actSecond)

	actNonSpawn := seedID(`
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ('odea/session.effort.set', $1, 'operator', 'coord@uq-box', 1, 'done', '{"level":"basic"}'::jsonb, $2) RETURNING id
	`, sNonSpawnAction, now.Add(-12*time.Minute))
	exec(`UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, sNonSpawnAction, actNonSpawn)

	exec(`
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ('odea/host.session.spawn', $1, 'operator', 'legacy1@uq-box', 1, 'done', '{"level":"basic"}'::jsonb, $2)
	`, sNullFallback, now.Add(-15*time.Minute))
	exec(`
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ('odea/host.session.spawn', $1, 'operator', 'legacy2@uq-box', 1, 'done', '{"level":"expert"}'::jsonb, $2)
	`, sNullFallback, now.Add(-14*time.Minute))
	exec(`
		INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
		VALUES ('odea/session.effort.set', $1, 'operator', 'ignored@uq-box', 1, 'done', '{"level":"basic"}'::jsonb, $2)
	`, sNullFallback, now.Add(-13*time.Minute))

	repo := postgres.NewSessionRepo(pool)

	lineageCases := []struct {
		name string
		ids  []int64
	}{
		{name: "chain_from_middle", ids: []int64{s2}},
		{name: "chain_and_cycles", ids: []int64{s4, c1, c4, sNoLaunch}},
		{name: "without_launch_only", ids: []int64{sNoLaunch}},
	}

	for _, tc := range lineageCases {
		t.Run("lineage/"+tc.name, func(t *testing.T) {
			gotCtx, gotCounter := dbtrace.WithCounter(ctx)
			got, err := repo.ListSessionLineage(gotCtx, userID, tc.ids)
			if err != nil {
				t.Fatalf("ListSessionLineage: %v", err)
			}
			if gotCounter.Count() > 2 {
				t.Fatalf("ListSessionLineage issued %d queries, want at most 2", gotCounter.Count())
			}

			want := queryLegacyLineage(t, ctx, pool, userID, tc.ids)
			if !reflect.DeepEqual(got.Edges, want.Edges) {
				t.Fatalf("edges differ\n got:  %+v\n want: %+v", got.Edges, want.Edges)
			}
			slices.SortFunc(got.Sessions, func(a, b sessionports.LineageSessionRow) int {
				return cmp.Compare(a.ID, b.ID)
			})
			slices.SortFunc(want.Sessions, func(a, b sessionports.LineageSessionRow) int {
				return cmp.Compare(a.ID, b.ID)
			})
			if !reflect.DeepEqual(got.Sessions, want.Sessions) {
				t.Fatalf("sessions differ\n got:  %+v\n want: %+v", got.Sessions, want.Sessions)
			}
		})
	}

	spawnCases := []struct {
		name string
		ids  []int64
	}{
		{name: "mixed_launch_and_unlaunched", ids: []int64{s1, s2, sNoLaunch, sNullFallback, sNonSpawnAction}},
		{name: "without_launch_only", ids: []int64{sNoLaunch}},
	}

	for _, tc := range spawnCases {
		t.Run("spawn_actions/"+tc.name, func(t *testing.T) {
			gotCtx, gotCounter := dbtrace.WithCounter(ctx)
			got, err := repo.ListSessionSpawnActions(gotCtx, tc.ids)
			if err != nil {
				t.Fatalf("ListSessionSpawnActions: %v", err)
			}
			if gotCounter.Count() != 1 {
				t.Fatalf("ListSessionSpawnActions issued %d queries, want 1", gotCounter.Count())
			}

			want := queryLegacySpawnActions(t, ctx, pool, tc.ids)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("spawn actions differ\n got:  %+v\n want: %+v", got, want)
			}
		})
	}
}

func queryLegacyLineage(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	ownerUserID int64,
	sessionIDs []int64,
) sessionports.SessionLineageData {
	t.Helper()
	var out sessionports.SessionLineageData
	edges, err := pool.Query(ctx, legacySessionLineageEdgesSQL, ownerUserID, sessionIDs)
	if err != nil {
		t.Fatalf("legacy lineage edges: %v", err)
	}
	defer edges.Close()
	var ids []int64
	seen := map[int64]struct{}{}
	for edges.Next() {
		var e sessionports.HandoffLineageEdge
		if err := edges.Scan(&e.PredecessorID, &e.SuccessorID, &e.TriggerKind, &e.RequestedAt, &e.DoneAt); err != nil {
			t.Fatalf("scan legacy lineage edge: %v", err)
		}
		e.RequestedAt, e.DoneAt = e.RequestedAt.UTC(), e.DoneAt.UTC()
		out.Edges = append(out.Edges, e)
		for _, id := range []int64{e.PredecessorID, e.SuccessorID} {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
	}
	if err := edges.Err(); err != nil {
		t.Fatalf("iterate legacy lineage edges: %v", err)
	}
	if len(ids) == 0 {
		return out
	}
	rows, err := pool.Query(ctx, `
		SELECT s.id, COALESCE(s.code, ''), COALESCE(s.role, ''),
		       COALESCE(NULLIF(s.adapter, ''), a.agent_type), s.model,
		       COALESCE(NULLIF(ta.billing_tier_override, ''), COALESCE(ta.billing_tier, '')),
		       COALESCE(ta.label, ''), s.started_at, s.ended_at
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		JOIN machines m ON m.id = a.machine_id
		LEFT JOIN tool_accounts ta ON ta.id = s.tool_account_id
		WHERE s.id = ANY($2::bigint[]) AND m.owner_user_id = $1
	`, ownerUserID, ids)
	if err != nil {
		t.Fatalf("legacy lineage sessions: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var row sessionports.LineageSessionRow
		var tier string
		if err := rows.Scan(&row.ID, &row.Code, &row.Role, &row.Tool, &row.Model, &tier, &row.AccountLabel, &row.StartedAt, &row.EndedAt); err != nil {
			t.Fatalf("scan legacy lineage session: %v", err)
		}
		row.BillingTier = domain.BillingTier(tier)
		out.Sessions = append(out.Sessions, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate legacy lineage sessions: %v", err)
	}
	return out
}

func queryLegacySpawnActions(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	sessionIDs []int64,
) []sessionports.SessionSpawnActionRow {
	t.Helper()
	rows, err := pool.Query(ctx, legacySessionSpawnActionsSQL, sessionIDs)
	if err != nil {
		t.Fatalf("legacy spawn actions: %v", err)
	}
	defer rows.Close()
	var out []sessionports.SessionSpawnActionRow
	for rows.Next() {
		var row sessionports.SessionSpawnActionRow
		if err := rows.Scan(&row.SessionID, &row.ResultRaw, &row.RequesterHandle, &row.OriginThreadID, &row.ParametersRaw); err != nil {
			t.Fatalf("scan legacy spawn action: %v", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate legacy spawn actions: %v", err)
	}
	return out
}
