package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

// TestDeliveryProbeCoversFetchPG18 checks on real PostgreSQL that the probe of
// a delivery pass names every session the read would serve, and stays silent on
// the sessions it would not: a probe too narrow loses messages.
func TestDeliveryProbeCoversFetchPG18(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	repo := postgres.NewOrchestrationRepo(pool)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}

	userID := insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('prbown', 'Probe Owner', 'prbown@example.test', FALSE, $1) RETURNING id`, now)
	machineID := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'prb-host', 'machine', $2) RETURNING id`, userID, now)
	newSession := func(name, code string) domain.DeliverySessionState {
		agentID := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
			VALUES ($1, 'claude-code', $2, 'example/repo', $3, $3) RETURNING id`, machineID, name, now)
		sessionID := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, 'claude-code', 'push', $3, $3) RETURNING id`, agentID, code, now)
		return domain.DeliverySessionState{SessionID: sessionID, AgentID: agentID, MachineID: machineID, OwnerUserID: userID, WakeMode: "push"}
	}
	author := newSession("author", "prb01")
	newThread := func() int64 {
		return insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, owner_user_id, last_activity_at)
			VALUES ('Probe thread', $1, $2, 'open', 'personal', $3, $2) RETURNING id`, author.AgentID, now, userID)
	}
	join := func(threadID int64, st domain.DeliverySessionState, readsFrom int64) {
		exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, reads_from)
			VALUES ($1, $2, $3, 'member', $4)`, threadID, st.AgentID, st.SessionID, readsFrom)
	}
	const messageSQL = `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'message', $3, $4, 'hello', $5) RETURNING id`
	post := func(threadID int64) int64 {
		return insert(messageSQL, threadID, userID, author.AgentID, author.SessionID, now)
	}

	// check compares the probe and the read for one session and its cursors.
	check := func(name string, st domain.DeliverySessionState, afterMsg, afterBC int64, want bool) {
		t.Helper()
		items, err := repo.FetchUndeliveredItems(ctx, st, afterMsg, afterBC, 50)
		if err != nil {
			t.Fatalf("%s: fetch: %v", name, err)
		}
		pending, err := repo.ListSessionsMaybePending(ctx, []orchestrationports.DeliveryProbe{
			{SessionID: st.SessionID, AgentID: st.AgentID, AfterMsgID: afterMsg, AfterBCID: afterBC},
		})
		if err != nil {
			t.Fatalf("%s: probe: %v", name, err)
		}
		if got := len(items) > 0; got != want || pending[st.SessionID] != want {
			t.Errorf("%s: read serves = %v, probe = %v, want %v", name, got, pending[st.SessionID], want)
		}
	}

	// A cursor far behind: pending until the thread is received.
	late := newSession("late", "prb02")
	lateThread := newThread()
	join(lateThread, late, 0)
	check("no message", late, 0, 0, false)
	lateMsg := post(lateThread)
	check("late cursor", late, 0, 0, true)
	exec(`INSERT INTO thread_receipts (session_id, thread_id, received_upto, mode) VALUES ($1, $2, $3, 'push')`,
		late.SessionID, lateThread, lateMsg)
	check("received", late, 0, 0, false)
	below := post(lateThread)
	check("unreceived just under the cursor", late, below+100, 0, true)
	check("unreceived far under the cursor", late, below+500, 0, false)

	// A thread joined at a reading point.
	joiner := newSession("joiner", "prb03")
	joinedThread := newThread()
	history := post(joinedThread)
	join(joinedThread, joiner, history)
	check("history before the reading point", joiner, 0, 0, false)
	post(joinedThread)
	check("message after the reading point", joiner, 0, 0, true)

	// A message committed out of order becomes visible once the older
	// transaction ends.
	ooo := newSession("out-of-order", "prb04")
	oooThread := newThread()
	join(oooThread, ooo, 0)
	open, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = open.Rollback(ctx) }()
	var early int64
	if err := open.QueryRow(ctx, messageSQL, oooThread, userID, author.AgentID, author.SessionID, now).Scan(&early); err != nil {
		t.Fatalf("insert in open transaction: %v", err)
	}
	higher := post(oooThread)
	check("older transaction still open", ooo, 0, 0, false)
	if err := open.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	check("committed out of order", ooo, higher, 0, true)

	// A breadcrumb alone, received or not, under the cursor.
	crumb := newSession("crumb", "prb05")
	crumbID := insert(`INSERT INTO breadcrumbs (to_agent, to_session, kind, line)
		VALUES ($1, $2, 'signal', 'ping') RETURNING id`, crumb.AgentID, crumb.SessionID)
	check("breadcrumb alone", crumb, 0, 0, true)
	check("unreceived breadcrumb under the cursor", crumb, 0, crumbID+10, true)
	exec(`UPDATE breadcrumbs SET received_at = $2 WHERE id = $1`, crumbID, now)
	check("received breadcrumb under the cursor", crumb, 0, crumbID+10, false)

	// An announcement alone, for a listening liaison outside the thread.
	liaison := newSession("liaison", "prb06")
	orgID := insert(`INSERT INTO organizations (name) VALUES ('Probe Org') RETURNING id`)
	teamID := insert(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Probe Team') RETURNING id`, orgID)
	exec(`INSERT INTO availabilities (agent_id, team_id, direction, granted_by, liaison_session_id)
		VALUES ($1, $2, 'listen', $3, $4)`, liaison.AgentID, teamID, userID, liaison.SessionID)
	teamThread := insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, team_id, last_activity_at)
		VALUES ('Team thread', $1, $2, 'open', 'team', $3, $2) RETURNING id`, author.AgentID, now, teamID)
	announced := insert(`INSERT INTO messages (thread_id, team_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'message', $3, $4, 'to the team', $5) RETURNING id`,
		teamThread, teamID, author.AgentID, author.SessionID, now.Add(time.Second))
	check("team message, not announced", liaison, 0, 0, false)
	exec(`INSERT INTO announcements (message_id, team_id) VALUES ($1, $2)`, announced, teamID)
	check("announcement alone", liaison, 0, 0, true)
	check("announcement under the cursor", liaison, announced, 0, false)

	reqTarget := newSession("reqtarget", "prb07")
	reqThread := newThread()
	openReq := insert(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'request', $3, $4, 'handle this', $5) RETURNING id`,
		reqThread, userID, author.AgentID, author.SessionID, now)
	exec(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3)`,
		openReq, reqTarget.AgentID, reqTarget.SessionID)
	afterAbsence := post(reqThread)
	join(reqThread, reqTarget, 0)
	exec(`INSERT INTO thread_receipts (session_id, thread_id, received_upto, mode) VALUES ($1, $2, $3, 'push')`,
		reqTarget.SessionID, reqThread, afterAbsence)
	check("open request written before entry under receipt and cursor", reqTarget, afterAbsence+500, 0, true)
	exec(`UPDATE sessions SET inbox_msg_cursor = $2 WHERE id = $1`, reqTarget.SessionID, afterAbsence+500)
	if _, _, err := repo.AdvanceDeliveryCursor(ctx, reqTarget.SessionID, afterAbsence+500, 0, domain.WakeModePush, now); err != nil {
		t.Fatalf("AdvanceDeliveryCursor for open request: %v", err)
	}
	check("open request after ack", reqTarget, afterAbsence+500, 0, false)

	// One query answers for all the sessions at once, each with its own cursors.
	pending, err := repo.ListSessionsMaybePending(ctx, []orchestrationports.DeliveryProbe{
		{SessionID: late.SessionID, AgentID: late.AgentID, AfterMsgID: below + 500},
		{SessionID: joiner.SessionID, AgentID: joiner.AgentID},
		{SessionID: liaison.SessionID, AgentID: liaison.AgentID},
	})
	if err != nil {
		t.Fatalf("probe of several sessions: %v", err)
	}
	if pending[late.SessionID] || !pending[joiner.SessionID] || !pending[liaison.SessionID] || len(pending) != 2 {
		t.Errorf("probe of several sessions = %v", pending)
	}
}
