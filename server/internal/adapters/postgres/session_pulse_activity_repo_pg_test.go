package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	sessionports "odea/server/internal/ports/session"
)

// TestPulseSessionActivityPG18 verifies per-session activity and visibility scoping.
func TestPulseSessionActivityPG18(t *testing.T) {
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

	callerID := insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('actcaller', 'Activity Caller', 'actcaller@example.test', TRUE, $1) RETURNING id`, now)
	otherID := insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('actother', 'Activity Other', 'actother@example.test', FALSE, $1) RETURNING id`, now)

	machineID := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'act-host', 'machine', $2) RETURNING id`, callerID, now)
	agentA := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'claude-code', 'alpha', 'example/repo', $2, $2) RETURNING id`, machineID, now)
	agentB := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'codex', 'beta', 'example/repo', $2, $2) RETURNING id`, machineID, now)
	agentH := insert(`INSERT INTO agents (machine_id, agent_type, user_id, name, repo, created_at, last_seen_at)
		VALUES ($1, 'human', $2, 'caller', '', $3, $3) RETURNING id`, machineID, callerID, now)

	sessA := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'act01', 'claude-code', 'poll', $2, $2) RETURNING id`, agentA, now.Add(-2*time.Hour))
	sessB := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'act02', 'codex', 'poll', $2, $2) RETURNING id`, agentB, now.Add(-2*time.Hour))

	otherMachineID := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'act-other-host', 'machine', $2) RETURNING id`, otherID, now)
	agentOtherH := insert(`INSERT INTO agents (machine_id, agent_type, user_id, name, repo, created_at, last_seen_at)
		VALUES ($1, 'human', $2, 'other', '', $3, $3) RETURNING id`, otherMachineID, otherID, now)

	orgID := insert(`INSERT INTO organizations (name, state, created_at)
		VALUES ('act-org', 'active', $1) RETURNING id`, now)
	teamID := insert(`INSERT INTO teams (organization_id, name, is_default, created_at)
		VALUES ($1, 'act-team', TRUE, $2) RETURNING id`, orgID, now)
	for _, uid := range []int64{callerID, otherID} {
		if _, err := pool.Exec(ctx, `INSERT INTO memberships (organization_id, user_id, role, created_at)
			VALUES ($1, $2, 'member', $3)`, orgID, uid, now); err != nil {
			t.Fatalf("seed membership: %v", err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO team_members (team_id, user_id, created_at)
			VALUES ($1, $2, $3)`, teamID, uid, now); err != nil {
			t.Fatalf("seed team member: %v", err)
		}
	}

	t1 := insert(`INSERT INTO threads (subject, created_by, created_session, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Visible Active', $1, $2, $3, 'open', 'personal', $4, $3) RETURNING id`, agentA, sessA, now.Add(-2*time.Hour), callerID)
	t2 := insert(`INSERT INTO threads (subject, created_by, created_session, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Visible Idle', $1, $2, $3, 'open', 'personal', $4, $3) RETURNING id`, agentA, sessA, now.Add(-2*time.Hour), callerID)
	// Hidden personal thread owned by otherID (must not be counted even though callerID is platform_admin).
	tHidden := insert(`INSERT INTO threads (subject, created_by, created_session, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Hidden', $1, $2, $3, 'open', 'personal', $4, $3) RETURNING id`, agentA, sessA, now.Add(-2*time.Hour), otherID)
	tPartOnly := insert(`INSERT INTO threads (subject, created_by, created_session, created_at, state, scope, team_id, team_visibility, last_activity_at)
		VALUES ('Participants Only', $1, $2, $3, 'open', 'team', $4, 'participants', $3) RETURNING id`, agentA, sessA, now.Add(-2*time.Hour), teamID)

	join := func(threadID, agentID int64, sessionID *int64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'member', $4)`, threadID, agentID, sessionID, now.Add(-2*time.Hour)); err != nil {
			t.Fatalf("seed participant: %v", err)
		}
	}
	join(t1, agentA, &sessA)
	join(t1, agentB, &sessB)
	join(t1, agentH, nil)
	join(t2, agentA, &sessA)
	join(tHidden, agentA, &sessA)
	join(tHidden, agentB, &sessB)
	join(tPartOnly, agentA, &sessA)
	join(tPartOnly, agentOtherH, nil)

	post := func(threadID, msgOwnerID, authorAgent int64, authorSess *int64, forAgent *int64, at time.Time) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, for_agent, content, created_at)
			VALUES ($1, $2, 'message', $3, $4, $5, 'hello', $6)`, threadID, msgOwnerID, authorAgent, authorSess, forAgent, at); err != nil {
			t.Fatalf("seed message: %v", err)
		}
	}
	post(t1, callerID, agentA, &sessA, &agentB, now.Add(-90*time.Minute))
	post(t1, callerID, agentA, &sessA, nil, now.Add(-10*time.Minute))
	post(t1, callerID, agentB, &sessB, &agentA, now.Add(-20*time.Minute))
	post(t1, callerID, agentH, nil, &agentA, now.Add(-5*time.Minute))
	post(tHidden, otherID, agentA, &sessA, &agentB, now.Add(-5*time.Minute))
	post(tHidden, otherID, agentB, &sessB, &agentA, now.Add(-5*time.Minute))
	post(tPartOnly, otherID, agentA, &sessA, &agentOtherH, now.Add(-5*time.Minute))

	repo := postgres.NewSessionRepo(pool)
	rows, err := repo.ListPulseSessionActivity(ctx, callerID, []int64{sessA}, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("ListPulseSessionActivity(caller): %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	wantCaller := sessionports.PulseSessionActivityRow{
		SessionID:              sessA,
		OpenThreads:            2,
		ActiveOpenThreads:      1,
		Interlocutors:          2,
		MessagesSent:           2,
		MessagesReceived:       2,
		WindowMessagesSent:     1,
		WindowMessagesReceived: 2,
	}
	if rows[0] != wantCaller {
		t.Fatalf("caller got %+v, want %+v", rows[0], wantCaller)
	}

	otherRows, err := repo.ListPulseSessionActivity(ctx, otherID, []int64{sessA}, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("ListPulseSessionActivity(other): %v", err)
	}
	if len(otherRows) != 1 {
		t.Fatalf("other got %d rows, want 1", len(otherRows))
	}
	wantOther := sessionports.PulseSessionActivityRow{
		SessionID:              sessA,
		OpenThreads:            2,
		ActiveOpenThreads:      2,
		Interlocutors:          2,
		MessagesSent:           2,
		MessagesReceived:       1,
		WindowMessagesSent:     2,
		WindowMessagesReceived: 1,
	}
	if otherRows[0] != wantOther {
		t.Fatalf("other got %+v, want %+v", otherRows[0], wantOther)
	}
}
