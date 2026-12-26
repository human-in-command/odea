package postgres_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/dbtrace"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/server/internal/reqcache"
	"odea/server/internal/testpg"
)

func TestThreadListConsolidatedQueriesParityAndCeilingPG17(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	one := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
		return id
	}
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}

	orgID := one(`INSERT INTO organizations (name, state) VALUES ('TL Perf Org', 'active') RETURNING id`)
	owner := one(`INSERT INTO users (login, display_name, email, state, created_at) VALUES ('tl-owner', 'TL Owner', 'tl-owner@example.test', 'active', $1) RETURNING id`, now)
	foreign := one(`INSERT INTO users (login, display_name, email, state, created_at) VALUES ('tl-foreign', 'TL Foreign', 'tl-foreign@example.test', 'active', $1) RETURNING id`, now)
	mustExec(`INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, 'admin'), ($1, $3, 'member')`, orgID, owner, foreign)

	teamID := one(`INSERT INTO teams (organization_id, name, context_tags, created_at) VALUES ($1, 'Core Team', ARRAY['work'], $2) RETURNING id`, orgID, now)
	mustExec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2), ($1, $3)`, teamID, owner, foreign)

	machOwn := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('box-own', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, owner, now)
	machFor := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('box-for', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, foreign, now)
	humanOwn := one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'tl-owner', 'human', '', $3, $3) RETURNING id`, machOwn, owner, now)
	agentOwn := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'agent-a', 'claude-code', 'app', $2, $2) RETURNING id`, machOwn, now)
	agentFor := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'agent-b', 'gemini', 'lib', $2, $2) RETURNING id`, machFor, now)

	sessOwn := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, model, started_at, last_seen_at) VALUES ($1, 'tlp01', 'cli', 'poll', 'claude-sonnet-4', $2, $2) RETURNING id`, agentOwn, now)
	sessFor := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, model, started_at, last_seen_at) VALUES ($1, 'tlf01', 'cli', 'poll', 'gemini-2.5-pro', $2, $2) RETURNING id`, agentFor, now)

	spaceWork := one(`INSERT INTO spaces (owner_user_id, key, label, is_default, created_at) VALUES ($1, 'work', 'Work', TRUE, $2) RETURNING id`, owner, now)
	repoWork := one(`INSERT INTO repositories (owner_user_id, canonical_key, display_name, current_version, created_at, updated_at) VALUES ($1, 'git.example.test/tl/app', 'app', 1, $2, $2) RETURNING id`, owner, now)
	mustExec(`INSERT INTO repository_spaces (repository_id, space_id) VALUES ($1, $2)`, repoWork, spaceWork)
	mustExec(`INSERT INTO repository_key_aliases (owner_user_id, repository_id, alias_key, created_at) VALUES ($1, $2, 'legacy/app', $3)`, owner, repoWork, now)
	mustExec(`INSERT INTO forge_aliases (owner_user_id, alias_host, canonical_host, created_at, created_by) VALUES ($1, 'git.alias.test', 'git.example.test', $2, 'tl-owner@odea')`, owner, now)
	mustExec(`INSERT INTO repository_presences (repository_id, machine_id, path, updated_by, updated_at) VALUES ($1, $2, '/src/app', 'tl-owner@odea', $3)`, repoWork, machOwn, now)
	mustExec(`UPDATE sessions SET repository_id = $2 WHERE id = $1`, sessOwn, repoWork)

	th1 := one(`INSERT INTO threads (subject, created_by, scope, owner_user_id, state, goal, goal_reviewed_at, created_at, last_activity_at) VALUES ('Own Work Thread', $1, 'personal', $2, 'open', 'Keep fast', $3, $3, $4) RETURNING id`, agentOwn, owner, now.Add(-time.Hour), now.Add(-2*time.Minute))
	th2 := one(`INSERT INTO threads (subject, created_by, scope, team_id, state, created_at, last_activity_at) VALUES ('Team Thread', $1, 'team', $2, 'open', $3, $4) RETURNING id`, humanOwn, teamID, now.Add(-time.Hour), now.Add(-time.Minute))
	mustExec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $3, $5, 'creator', $7), ($1, $4, NULL, 'member', $7), ($2, $4, NULL, 'creator', $7), ($2, $6, $8, 'member', $7)`, th1, th2, agentOwn, humanOwn, sessOwn, agentFor, now, sessFor)

	mustExec(`INSERT INTO thread_pins (user_id, thread_id, kind, pinned_at) VALUES ($1, $2, 'pin', $3)`, owner, th1, now)
	mustExec(`INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, set_at, state) VALUES ($1, 1, 'check in', $2, $3, $2, $4, $5, 'active')`, th1, now.Add(time.Hour), now.Add(2*time.Hour), humanOwn, now)

	msg1 := one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at) VALUES ($1, $2, 'message', $3, $4, 'hello', $5) RETURNING id`, th1, owner, agentOwn, sessOwn, now.Add(-30*time.Minute))
	mustExec(`INSERT INTO messages (thread_id, owner_user_id, kind, event, event_data, content, created_at) VALUES ($1, $2, 'system', 'goal', '{"confirmed":true}'::jsonb, 'goal ok', $3)`, th1, owner, now.Add(-10*time.Minute))
	reqMsg := one(`INSERT INTO messages (thread_id, team_id, kind, author_agent, author_session, content, created_at) VALUES ($1, $2, 'request', $3, $4, 'please review', $5) RETURNING id`, th2, teamID, agentFor, sessFor, now.Add(-5*time.Minute))
	mustExec(`INSERT INTO request_statuses (message_id, agent_id, received_at, received_mode) VALUES ($1, $2, $3, 'poll')`, reqMsg, humanOwn, now)

	msgRepo := postgres.NewMessagingRepo(pool)
	uiRepo := postgres.NewUIRepo(pool)

	ltCtx, ltCounter := dbtrace.WithCounter(ctx)
	filter := domain.ThreadFilter{OwnerUserID: owner, TeamIDs: []int64{teamID}, Limit: 1}
	p1, total1, err := msgRepo.ListThreads(ltCtx, filter)
	if err != nil {
		t.Fatalf("ListThreads(p1): %v", err)
	}
	if total1 != 2 || len(p1) != 1 || p1[0].ID != th2 {
		t.Fatalf("ListThreads(p1) = (%d items, total=%d), want [th2] total=2", len(p1), total1)
	}
	filter.AfterID = th2
	p2, total2, err := msgRepo.ListThreads(ltCtx, filter)
	if err != nil {
		t.Fatalf("ListThreads(p2): %v", err)
	}
	if total2 != 2 || len(p2) != 1 || p2[0].ID != th1 {
		t.Fatalf("ListThreads(p2) = (%d items, total=%d), want [th1] total=2", len(p2), total2)
	}
	filter.AfterID = th1
	p3, total3, err := msgRepo.ListThreads(ltCtx, filter)
	if err != nil {
		t.Fatalf("ListThreads(tail): %v", err)
	}
	if total3 != 2 || len(p3) != 0 {
		t.Fatalf("ListThreads(tail) = (%d items, total=%d), want [] total=2", len(p3), total3)
	}
	if ltCounter.Count() != 3 {
		t.Fatalf("3 ListThreads calls issued %d SQL queries, want 3", ltCounter.Count())
	}

	byIDsCtx, byIDsCounter := dbtrace.WithCounter(ctx)
	byIDs, err := msgRepo.ListThreadsByIDs(byIDsCtx, []int64{th1, th2})
	if err != nil || len(byIDs) != 2 || byIDs[0].ID != th2 || byIDs[1].ID != th1 {
		t.Fatalf("ListThreadsByIDs = %+v, err=%v", byIDs, err)
	}
	if byIDsCounter.Count() != 1 {
		t.Fatalf("ListThreadsByIDs issued %d SQL queries, want 1", byIDsCounter.Count())
	}

	bCtx, bCounter := dbtrace.WithCounter(ctx)
	bundle, err := msgRepo.LoadThreadListBundle(bCtx, messagingports.ThreadListBundleInput{
		ViewerUserID:  owner,
		ThreadIDs:     []int64{th1, th2},
		GoalThreadIDs: []int64{th1},
		GoalSinceAts:  []time.Time{now.Add(-time.Hour)},
	})
	if err != nil {
		t.Fatalf("LoadThreadListBundle: %v", err)
	}
	if bCounter.Count() != 1 {
		t.Fatalf("LoadThreadListBundle issued %d SQL queries, want 1", bCounter.Count())
	}
	if bundle.HumanAgentID != humanOwn || len(bundle.Pins) != 1 || len(bundle.NextWakeups) != 1 {
		t.Fatalf("unexpected bundle viewer/pins/wakeups: %+v", bundle)
	}
	if len(bundle.GoalMessageCounts) != 1 || bundle.GoalMessageCounts[0].Count != 1 {
		t.Fatalf("goal message counts = %+v, want th1=1", bundle.GoalMessageCounts)
	}
	if len(bundle.OpenRequestCounts) != 1 || bundle.OpenRequestCounts[0].ThreadID != th2 || bundle.OpenRequestCounts[0].Count != 1 {
		t.Fatalf("open request counts = %+v, want th2=1", bundle.OpenRequestCounts)
	}
	lastByThread := map[int64]messagingports.ThreadLastMessageRaw{}
	for _, lm := range bundle.LastMessages {
		lastByThread[lm.ThreadID] = lm
	}
	if lastByThread[th1].MessageID != msg1 {
		t.Fatalf("th1 last visible message = %d, want %d (confirmed goal skipped)", lastByThread[th1].MessageID, msg1)
	}
	if lastByThread[th2].Author == nil || *lastByThread[th2].Author != "agent-b" {
		t.Fatalf("th2 last author = %v, want bare foreign name 'agent-b'", lastByThread[th2].Author)
	}

	tCtx, tCounter := dbtrace.WithCounter(ctx)
	teams, err := msgRepo.LookupThreadTeams(tCtx, []int64{teamID})
	if err != nil || !reflect.DeepEqual(teams[teamID].ContextTags, []string{"work"}) || tCounter.Count() != 1 {
		t.Fatalf("LookupThreadTeams = %+v, err=%v, queries=%d", teams, err, tCounter.Count())
	}

	tcCtx, tcCounter := dbtrace.WithCounter(ctx)
	tcIn := uiRepo.LoadThreadContextInputs(tcCtx, []int64{th1, th2}, owner)
	if tcIn.RowsErr != nil || tcIn.AwaitingErr != nil || tcIn.WakeupErr != nil || tcCounter.Count() != 1 {
		t.Fatalf("LoadThreadContextInputs errs=(%v,%v,%v) queries=%d", tcIn.RowsErr, tcIn.AwaitingErr, tcIn.WakeupErr, tcCounter.Count())
	}
	if !reflect.DeepEqual(tcIn.AwaitingIDs, []int64{th2}) || !reflect.DeepEqual(tcIn.WakeupIDs, []int64{th1}) {
		t.Fatalf("awaiting=%v wakeup=%v, want [%d] and [%d]", tcIn.AwaitingIDs, tcIn.WakeupIDs, th2, th1)
	}

	piCtx, piCounter := dbtrace.WithCounter(reqcache.WithProjectIndexes(ctx))
	idx1, err := uiRepo.LoadProjectIndex(piCtx, owner)
	if err != nil {
		t.Fatalf("LoadProjectIndex: %v", err)
	}
	idx2, err := uiRepo.LoadProjectIndex(piCtx, owner)
	if err != nil {
		t.Fatalf("LoadProjectIndex cached: %v", err)
	}
	if piCounter.Count() != 1 {
		t.Fatalf("LoadProjectIndex issued %d SQL queries, want 1", piCounter.Count())
	}
	p, ok := idx2.Resolve(domain.SessionProjectInput{Remote: "https://git.alias.test/tl/app.git", MachineID: machOwn})
	if !ok || p.ID != repoWork || !reflect.DeepEqual(p.Spaces, []string{"work"}) || idx1 != idx2 {
		t.Fatalf("resolved project = %+v (ok=%v)", p, ok)
	}

	utCtx, utCounter := dbtrace.WithCounter(reqcache.WithUserTeams(ctx))
	t1, err := msgRepo.ListUserTeamIDs(utCtx, owner)
	if err != nil {
		t.Fatalf("ListUserTeamIDs: %v", err)
	}
	t2, err := msgRepo.ListUserTeamIDs(utCtx, owner)
	if err != nil {
		t.Fatalf("ListUserTeamIDs cached: %v", err)
	}
	if !reflect.DeepEqual(t1, []int64{teamID}) || !reflect.DeepEqual(t1, t2) || utCounter.Count() != 1 {
		t.Fatalf("ListUserTeamIDs t1=%v t2=%v queries=%d", t1, t2, utCounter.Count())
	}
}
