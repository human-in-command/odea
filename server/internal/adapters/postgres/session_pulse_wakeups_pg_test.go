package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestPulseScheduledWakeupsPG(t *testing.T) {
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

	callerID := insert(`INSERT INTO users (login, display_name, email, platform_admin, wakeups_paused, created_at)
		VALUES ('pwcaller', 'Caller', 'pwcaller@example.test', FALSE, FALSE, $1) RETURNING id`, now)
	pausedOwnerID := insert(`INSERT INTO users (login, display_name, email, platform_admin, wakeups_paused, created_at)
		VALUES ('pwpaused', 'Paused Owner', 'pwpaused@example.test', FALSE, TRUE, $1) RETURNING id`, now)

	orgID := insert(`INSERT INTO organizations (name, created_at)
		VALUES ('PW Org', $1) RETURNING id`, now)
	teamID := insert(`INSERT INTO teams (organization_id, name, created_at)
		VALUES ($1, 'PW Team', $2) RETURNING id`, orgID, now)
	for _, uid := range []int64{callerID, pausedOwnerID} {
		if _, err := pool.Exec(ctx, `INSERT INTO memberships (organization_id, user_id, role, created_at)
			VALUES ($1, $2, 'member', $3)`, orgID, uid, now); err != nil {
			t.Fatalf("seed membership: %v", err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO team_members (team_id, user_id, created_at)
			VALUES ($1, $2, $3)`, teamID, uid, now); err != nil {
			t.Fatalf("seed team_member: %v", err)
		}
	}

	mkAgent := func(owner int64, mach, name, code string) (int64, int64, int64) {
		mID := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
			VALUES ($1, $2, 'machine', $3) RETURNING id`, owner, mach, now)
		aID := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
			VALUES ($1, 'claude-code', $2, 'example/repo', $3, $3) RETURNING id`, mID, name, now)
		sID := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'claude-code', 'poll', $3, $3) RETURNING id`, aID, code, now)
		return mID, aID, sID
	}

	callerMach, callerAgent, callerSess := mkAgent(callerID, "m-caller", "ag1", "pw001")
	otherSess := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'pw002', 'claude-code', 'poll', $2, $2) RETURNING id`, callerAgent, now)
	_, foreignAgent, foreignSess := mkAgent(pausedOwnerID, "m-foreign", "ag2", "pw003")

	personalCaller := insert(`INSERT INTO threads (subject, created_by, created_session, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Caller personal', $1, $2, $3, 'open', 'personal', $4, $3) RETURNING id`, callerAgent, callerSess, now, callerID)
	freeUnjoined := insert(`INSERT INTO threads (subject, created_by, created_session, created_at, state, scope, access, owner_user_id, last_activity_at)
		VALUES ('Free unjoined', $1, $2, $3, 'open', 'personal', 'free', $4, $3) RETURNING id`, callerAgent, otherSess, now, callerID)
	teamShared := insert(`INSERT INTO threads (subject, created_by, created_session, created_at, state, scope, team_id, last_activity_at)
		VALUES ('Team shared', $1, $2, $3, 'open', 'team', $4, $3) RETURNING id`, foreignAgent, foreignSess, now, teamID)
	privateForeign := insert(`INSERT INTO threads (subject, created_by, created_session, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Foreign private', $1, $2, $3, 'open', 'personal', $4, $3) RETURNING id`, foreignAgent, foreignSess, now, pausedOwnerID)

	if _, err := pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'member', $4)`, personalCaller, callerAgent, callerSess, now); err != nil {
		t.Fatalf("seed participant personalCaller: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'member', $4)`, freeUnjoined, callerAgent, otherSess, now); err != nil {
		t.Fatalf("seed participant freeUnjoined: %v", err)
	}

	fire1 := now.Add(1 * time.Hour)
	fire2 := now.Add(2 * time.Hour)
	if _, err := pool.Exec(ctx, `INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, state)
		VALUES ($1, 1, 'Ping caller', $2, $2, $2, $3, 'active')`, personalCaller, fire1, callerAgent); err != nil {
		t.Fatalf("seed wakeup 1: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, state, finished_at)
		VALUES ($1, 2, 'Old wakeup', $2, $2, NULL, $3, 'done', $4)`, personalCaller, fire1, callerAgent, now); err != nil {
		t.Fatalf("seed wakeup 2: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, state)
		VALUES ($1, 1, 'Free unjoined wakeup', $2, $2, $2, $3, 'active')`, freeUnjoined, fire1, callerAgent); err != nil {
		t.Fatalf("seed wakeup free: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO wakeups (thread_id, number, body, first_fire_at, interval_seconds, ends_at, next_fire_at, set_by_agent, state)
		VALUES ($1, 1, 'Team watch', $2, 1800, $3, $2, $4, 'active')`, teamShared, fire2, fire2.Add(2*time.Hour), foreignAgent); err != nil {
		t.Fatalf("seed wakeup 3: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, state)
		VALUES ($1, 1, 'Secret wakeup', $2, $2, $2, $3, 'active')`, privateForeign, fire1, foreignAgent); err != nil {
		t.Fatalf("seed wakeup 4: %v", err)
	}

	msgRepo := postgres.NewMessagingRepo(pool)
	sessActor := domain.Actor{Kind: domain.ActorSession, UserID: callerID, AgentID: callerAgent, SessionID: callerSess}
	visibleIDs, err := msgRepo.ListThreadIDs(ctx, domain.ThreadFilter{
		OwnerUserID: callerID,
		TeamIDs:     []int64{teamID},
		AgentID:     callerAgent,
		State:       domain.ThreadStateOpen,
	})
	if err != nil {
		t.Fatalf("ListThreadIDs(owner view): %v", err)
	}
	for _, id := range visibleIDs {
		if id == privateForeign {
			t.Fatalf("privateForeign %d leaked into owner visibleIDs: %v", privateForeign, visibleIDs)
		}
	}

	repo := postgres.NewSessionRepo(pool)
	gotSess, err := repo.ListPulseScheduledWakeups(ctx, sessActor, visibleIDs)
	if err != nil {
		t.Fatalf("ListPulseScheduledWakeups(session): %v", err)
	}
	if len(gotSess) != 3 {
		t.Fatalf("session got %d wakeups, want 3: %+v", len(gotSess), gotSess)
	}
	if gotSess[0].ThreadID != personalCaller || !gotSess[0].CanReadBody || gotSess[0].Body != "Ping caller" {
		t.Fatalf("joined wakeup = %+v, want thread %d CanReadBody=true", gotSess[0], personalCaller)
	}
	if gotSess[1].ThreadID != freeUnjoined || gotSess[1].CanReadBody || gotSess[1].Body != "" {
		t.Fatalf("unjoined wakeup = %+v, want thread %d CanReadBody=false empty Body", gotSess[1], freeUnjoined)
	}
	if gotSess[2].ThreadID != teamShared || gotSess[2].CanReadBody || gotSess[2].Body != "" || !gotSess[2].Paused {
		t.Fatalf("team wakeup = %+v, want thread %d CanReadBody=false paused=true", gotSess[2], teamShared)
	}

	opActor := domain.Actor{Kind: domain.ActorOperator, UserID: callerID}
	gotOp, err := repo.ListPulseScheduledWakeups(ctx, opActor, visibleIDs)
	if err != nil {
		t.Fatalf("ListPulseScheduledWakeups(operator): %v", err)
	}
	if len(gotOp) != 3 || !gotOp[1].CanReadBody || gotOp[1].Body != "Free unjoined wakeup" {
		t.Fatalf("operator got %+v, want 3 wakeups with readable body", gotOp)
	}

	machActor := domain.Actor{Kind: domain.ActorMachine, UserID: callerID, MachineID: callerMach}
	gotMach, err := repo.ListPulseScheduledWakeups(ctx, machActor, visibleIDs)
	if err != nil {
		t.Fatalf("ListPulseScheduledWakeups(machine): %v", err)
	}
	if len(gotMach) != 0 {
		t.Fatalf("machine got %+v, want 0", gotMach)
	}
}
