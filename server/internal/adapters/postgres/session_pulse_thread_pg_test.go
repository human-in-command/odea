package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
)

// TestPulseThreadFilterPG18 checks on real PostgreSQL which sessions the thread
// filter of the pulse keeps: the participating ones, and every session of an
// agent that takes part without naming one, on any machine.
func TestPulseThreadFilterPG18(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}

	ownerID := insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('plsown', 'Pulse Owner', 'plsown@example.test', FALSE, $1) RETURNING id`, now)
	agentOn := func(machine, name string) int64 {
		machineID := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
			VALUES ($1, $2, 'machine', $3) RETURNING id`, ownerID, machine, now)
		return insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
			VALUES ($1, 'claude-code', $2, 'example/repo', $3, $3) RETURNING id`, machineID, name, now)
	}
	session := func(agentID int64, code string) int64 {
		return insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'claude-code', 'poll', $3, $3) RETURNING id`, agentID, code, now)
	}

	named := agentOn("pls-host-a", "named")
	namedIn, _ := session(named, "pls01"), session(named, "pls02")
	whole := agentOn("pls-host-b", "whole")
	wholeOne, wholeTwo := session(whole, "pls03"), session(whole, "pls04")
	outside := agentOn("pls-host-c", "outside")
	session(outside, "pls05")

	threadID := insert(`INSERT INTO threads (subject, created_by, created_session, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Filtered', $1, $2, $3, 'open', 'personal', $4, $3) RETURNING id`, named, namedIn, now, ownerID)
	join := func(agentID int64, sessionID *int64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)`, threadID, agentID, sessionID, now); err != nil {
			t.Fatalf("seed participant: %v", err)
		}
	}
	join(named, &namedIn)
	// Both forms of participation for the same agent: every session stays.
	join(whole, &wholeOne)
	join(whole, nil)

	repo := postgres.NewSessionRepo(pool)
	agents, err := repo.ListPulseAgents(ctx, false, ownerID, threadID)
	if err != nil {
		t.Fatalf("ListPulseAgents: %v", err)
	}
	var agentIDs []int64
	for _, a := range agents {
		agentIDs = append(agentIDs, a.ID)
	}
	slices.Sort(agentIDs)
	if !slices.Equal(agentIDs, []int64{named, whole}) {
		t.Fatalf("agents = %v, want %v", agentIDs, []int64{named, whole})
	}

	rows, err := repo.ListPulseOpenSessions(ctx, agentIDs, false, ownerID, threadID)
	if err != nil {
		t.Fatalf("ListPulseOpenSessions: %v", err)
	}
	var got []int64
	for _, row := range rows {
		got = append(got, row.SessionID)
	}
	slices.Sort(got)
	if want := []int64{namedIn, wholeOne, wholeTwo}; !slices.Equal(got, want) {
		t.Fatalf("sessions = %v, want %v", got, want)
	}

	unfiltered, err := repo.ListPulseAgents(ctx, false, ownerID, 0)
	if err != nil || len(unfiltered) != 3 {
		t.Fatalf("without the filter: %d agents, err = %v", len(unfiltered), err)
	}
}
