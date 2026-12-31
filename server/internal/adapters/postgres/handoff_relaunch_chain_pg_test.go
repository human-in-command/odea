package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestHandoffRelaunchChainPG17(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	orchRepo := postgres.NewOrchestrationRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	now := time.Now().UTC().Truncate(time.Second)

	var ownerID, machineID, agentID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('chain', 'Relaunch Chain', 'chain@example.test', TRUE, $1)
		RETURNING id
	`, now).Scan(&ownerID); err != nil {
		t.Fatalf("seed owner: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'chain-host', 'machine', $2) RETURNING id
	`, ownerID, now).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'gemini', 'chain-worker', 'example/repo', $2, $2) RETURNING id
	`, machineID, now).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}

	codes := 0
	session := func(relaunchOf *int64, endedAt *time.Time) int64 {
		t.Helper()
		codes++
		var endReason *string
		if endedAt != nil {
			reason := "stop_requested"
			if relaunchOf != nil {
				reason = "handoff"
			}
			endReason = &reason
		}
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO sessions (agent_id, code, adapter, wake_mode, relaunch_of, ended_at, end_reason, started_at, last_seen_at)
			VALUES ($1, $5, 'gemini', 'push', $2, $3, $6, $4, $4)
			RETURNING id
		`, agentID, relaunchOf, endedAt, now.Add(-time.Hour), fmt.Sprintf("c%04d", codes), endReason).Scan(&id); err != nil {
			t.Fatalf("seed session: %v", err)
		}
		return id
	}
	ended := func() *time.Time {
		at := now.Add(-30 * time.Minute)
		return &at
	}
	handedOver := func(predecessor int64) int64 {
		return session(&predecessor, ended())
	}
	spawn := func(requester, target int64, role string) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO actions (type, target_session_id, requester_kind, requester_session_id, requester_handle,
				depth, state, parameters, requested_at)
			VALUES ('odea/host.session.spawn', $1, 'agent', $2, 'chain-worker@chain-host', 1, 'done', $3::jsonb, $4)
			RETURNING id
		`, target, requester, `{"role":"`+role+`"}`, now.Add(-time.Hour)).Scan(&id); err != nil {
			t.Fatalf("seed spawn: %v", err)
		}
		return id
	}
	listed := func(current int64) map[int64]domain.HandoffLaunchedSession {
		t.Helper()
		sessions, _, err := orchRepo.ListAliveSpawnedSessions(ctx, current)
		if err != nil {
			t.Fatalf("ListAliveSpawnedSessions(%d): %v", current, err)
		}
		out := make(map[int64]domain.HandoffLaunchedSession, len(sessions))
		for _, item := range sessions {
			out[item.ActionID] = item
		}
		return out
	}

	launcher := session(nil, nil)
	launched := session(nil, nil)
	first := handedOver(launched)
	second := handedOver(first)
	living := session(&second, nil)
	actionTwice := spawn(launcher, launched, "twice handed over")
	if got, ok := listed(launcher)[actionTwice]; !ok || got.SessionID != living {
		t.Fatalf("twice handed over: got %+v, want living successor %d", got, living)
	}

	chainHead := session(nil, nil)
	current := chainHead
	for range 30 {
		current = handedOver(current)
	}
	deep := session(nil, nil)
	deepAction := spawn(chainHead, deep, "launched long ago")
	if _, ok := listed(current)[deepAction]; !ok {
		t.Fatalf("a session launched 30 handoffs ago must be listed")
	}
	if rows, err := sessRepo.ListPulseSessionAncestors(ctx, []int64{current}, ownerID); err != nil {
		t.Fatalf("ListPulseSessionAncestors: %v", err)
	} else {
		found := false
		for _, row := range rows {
			found = found || row.SessionID == chainHead
		}
		if !found {
			t.Fatalf("the pulse tree of a session with 30 handoffs must keep its launcher %d", chainHead)
		}
	}

	dead := session(nil, ended())
	handedOver(dead)
	deadAction := spawn(launcher, dead, "whole chain ended")
	if _, ok := listed(launcher)[deadAction]; ok {
		t.Fatalf("a launched session whose whole chain has ended must not be listed")
	}

	asleep := session(nil, ended())
	if _, err := pool.Exec(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle,
			owner_user_id, handoff_note, reason, requested_at, deposited_at, trigger_kind)
		VALUES ($1, $2, 'hibernated', 'operator', 'chain@odea', $3, 'Preserved state.', 'warm hibernate', $4, $4, 'hibernate')
	`, asleep, agentID, ownerID, now.Add(-30*time.Minute)); err != nil {
		t.Fatalf("seed hibernated handoff: %v", err)
	}
	asleepAction := spawn(launcher, asleep, "asleep")
	if got, ok := listed(launcher)[asleepAction]; !ok || got.State != "hibernated" || got.SessionID != asleep {
		t.Fatalf("a launched session that is asleep must be listed as hibernated: %+v", got)
	}

	predecessor := session(nil, ended())
	self := session(&predecessor, nil)
	ownSpawn := spawn(predecessor, self, "its own launcher's successor")
	if _, ok := listed(self)[ownSpawn]; ok {
		t.Fatalf("a session must not appear in its own list")
	}

	many := session(nil, nil)
	var total int
	for range domain.HandoffLaunchedListMax + 5 {
		target := session(nil, nil)
		spawn(many, target, "bulk")
		total++
	}
	bulk, omitted, err := orchRepo.ListAliveSpawnedSessions(ctx, many)
	if err != nil {
		t.Fatalf("ListAliveSpawnedSessions(bulk): %v", err)
	}
	if len(bulk) != domain.HandoffLaunchedListMax || omitted != 5 {
		t.Fatalf("bulk list = %d shown, %d omitted; want %d and 5", len(bulk), omitted, domain.HandoffLaunchedListMax)
	}

	failedSource := session(nil, nil)
	session(&failedSource, ended())
	failedAction := spawn(launcher, failedSource, "successor ended, source alive")
	occurrences := 0
	failedSessions, _, err := orchRepo.ListAliveSpawnedSessions(ctx, launcher)
	if err != nil {
		t.Fatalf("ListAliveSpawnedSessions(failed successor): %v", err)
	}
	for _, item := range failedSessions {
		if item.ActionID == failedAction {
			occurrences++
			if item.SessionID != failedSource {
				t.Fatalf("a live source with an ended successor must be listed under the source %d, got %d", failedSource, item.SessionID)
			}
		}
	}
	if occurrences != 1 {
		t.Fatalf("a live source with an ended successor must be listed once, got %d", occurrences)
	}

	wokenSource := session(nil, ended())
	if _, err := pool.Exec(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle,
			owner_user_id, handoff_note, reason, requested_at, deposited_at, trigger_kind)
		VALUES ($1, $2, 'hibernated', 'operator', 'chain@odea', $3, 'Preserved state.', 'warm hibernate', $4, $4, 'hibernate')
	`, wokenSource, agentID, ownerID, now.Add(-30*time.Minute)); err != nil {
		t.Fatalf("seed woken handoff: %v", err)
	}
	wokenAction := spawn(launcher, wokenSource, "woken then ended")
	if _, ok := listed(launcher)[wokenAction]; !ok {
		t.Fatalf("a sleeping source must be listed before it wakes")
	}
	if _, err := pool.Exec(ctx, `UPDATE handoffs SET state = 'done', done_at = $2 WHERE session_id = $1`, wokenSource, now); err != nil {
		t.Fatalf("simulate wake and end: %v", err)
	}
	if _, ok := listed(launcher)[wokenAction]; ok {
		t.Fatalf("a source woken then ended must not be listed")
	}

	loopA := session(nil, nil)
	loopB := session(&loopA, nil)
	if _, err := pool.Exec(ctx, `UPDATE sessions SET relaunch_of = $1 WHERE id = $2`, loopB, loopA); err != nil {
		t.Fatalf("close the loop: %v", err)
	}
	loopTarget := session(nil, nil)
	loopAction := spawn(loopB, loopTarget, "in a loop")
	if _, ok := listed(loopA)[loopAction]; !ok {
		t.Fatalf("a loop in relaunch_of must end the walk, not hide the launched session")
	}
}
