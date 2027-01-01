package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

// Another owner's sessions, handoffs and incidents are never part of a launch (#836).
func TestListOwnerLaunchChainsStaysWithinOwner(t *testing.T) {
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
	newOwner := func(login string) (user, agent int64) {
		user = seedID(`INSERT INTO users (login, display_name, email, state) VALUES ($1, $1, $1 || '@example.test', 'active') RETURNING id`, login)
		machine := seedID(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ($1 || '-box', $2, 'machine', FALSE, FALSE, $3) RETURNING id`, login, user, now)
		agent = seedID(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'um-agent', 'claude-code', 'repo-um', $2, $2) RETURNING id`, machine, now)
		return user, agent
	}
	owner, agent := newOwner("um-owner")
	other, otherAgent := newOwner("um-other")

	exec(`ALTER TABLE sessions DROP CONSTRAINT IF EXISTS sessions_code_key`)
	newSession := func(agentID int64, code string) int64 {
		return seedID(`
			INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at, ended_at, end_reason)
			VALUES ($1, $2, 'claude-code', 'push', $3, $3, $3, 'handoff') RETURNING id
		`, agentID, code, now.Add(-time.Hour))
	}
	first := newSession(agent, "um001")
	woken := newSession(agent, "um001")
	foreign := newSession(otherAgent, "um003")

	handoff := func(ownerID, agentID, from, to int64, trigger string) {
		exec(`
			INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, handoff_note, successor_session_id, trigger_kind, requested_at, done_at)
			VALUES ($1, $2, 'done', 'agent', 'um-agent@um-box', $3, 'handoff', $4, $5, $6, $6)
		`, from, agentID, ownerID, to, trigger, now)
	}
	handoff(owner, agent, first, woken, "hibernate")
	handoff(other, otherAgent, woken, foreign, "manual")
	exec(`INSERT INTO connector_incidents (kind, severity, message, session_code, session_id, owner_user_id) VALUES ('session_stuck', 'critical', 'stuck', 'um001', $2, $1)`, other, first)
	exec(`INSERT INTO connector_incidents (kind, severity, message, session_code, session_id, owner_user_id) VALUES ('session_stuck', 'critical', 'stuck', 'um001', $2, $1)`, owner, woken)

	got, err := postgres.NewSessionRepo(pool).ListOwnerLaunchChains(ctx, owner, []int64{first, foreign})
	if err != nil {
		t.Fatalf("ListOwnerLaunchChains: %v", err)
	}
	if len(got.Edges) != 1 || got.Edges[0] != (domain.UsageChainEdge{PredecessorID: first, SuccessorID: woken, Trigger: domain.HandoffTriggerHibernate}) {
		t.Fatalf("edges = %+v, want only the owner's", got.Edges)
	}
	stuck := map[int64]bool{}
	var ids []int64
	for _, s := range got.Sessions {
		ids = append(ids, s.ID)
		stuck[s.ID] = s.Stuck
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []int64{first, woken}) {
		t.Fatalf("sessions = %v, want %d and %d only", ids, first, woken)
	}
	if stuck[first] || !stuck[woken] {
		t.Fatalf("stuck = %v, want only the owner's incident on %d", stuck, woken)
	}
}
