package postgres_test

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

func TestRecordedActivityReadsWhatHappened(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	start := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	minute := func(count int) time.Time { return start.Add(time.Duration(count) * time.Minute) }

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	run := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	alice := one(`INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@example.test') RETURNING id`)
	machine := one(`INSERT INTO machines (name, owner_user_id, kind) VALUES ('laptop', $1, 'machine') RETURNING id`, alice)
	person := one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo) VALUES ($1, $2, 'alice', 'human', '') RETURNING id`, machine, alice)
	worker := one(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'worker', 'tool-a', 'demo') RETURNING id`, machine)
	session := func(code string, startedAt time.Time, spawn *int64) int64 {
		t.Helper()
		return one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, spawn_action_id)
			VALUES ($1, $2, 'cli', 'poll', $3, $4) RETURNING id`, worker, code, startedAt, spawn)
	}
	top := session("top01", minute(-60), nil)
	launch := func(at int, parent *int64, state string, thread int64, params string) int64 {
		t.Helper()
		return one(`INSERT INTO actions (type, target_session_id, requester_kind, requester_agent_id, requester_session_id,
				requester_handle, origin_thread_id, parent_action_id, depth, state, parameters, requested_at)
			VALUES ($8, $1, 'agent', $2, $1, 'worker@laptop', $3, $4, 1, $5, $6::jsonb, $7) RETURNING id`,
			top, worker, thread, parent, state, params, minute(at), domain.ActionTypeSessionSpawn)
	}
	thread := func(subject string, at int) int64 {
		t.Helper()
		return one(`INSERT INTO threads (subject, created_by, created_session, created_at, last_activity_at, scope, owner_user_id)
			VALUES ($1, $2, $3, $4, $4, 'personal', $5) RETURNING id`, subject, worker, top, minute(at), alice)
	}
	task, liaison := thread("One task", 1), thread("One liaison", 2)
	old := thread("Closed before", -50)
	run(`UPDATE threads SET state = 'closed', closed_at = $2 WHERE id = $1`, old, minute(-40))
	run(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'creator', $4)`, task, worker, top, minute(1))

	failed := launch(3, nil, "failed", task, `{"level": "advanced"}`)
	retried := launch(4, &failed, "done", task, `{"level": "advanced", "brief": "A private text."}`)
	left := session("left1", minute(5), &retried)
	run(`UPDATE actions SET result_session_id = $2 WHERE id = $1`, retried, left)
	lineage := one(`INSERT INTO session_lineages (current_session_id) VALUES ($1) RETURNING id`, left)
	relay := session("left2", minute(40), nil)
	run(`UPDATE sessions SET lineage_id = $1 WHERE id = ANY($2::bigint[])`, lineage, []int64{left, relay})
	run(`UPDATE sessions SET ended_at = $2, end_reason = 'handoff' WHERE id = $1`, left, minute(40))

	event := func(at int, name, data string, author, session *int64) int64 {
		t.Helper()
		return one(`INSERT INTO messages (thread_id, owner_user_id, kind, content, event, event_data, caused_by_agent, caused_by_session, created_at)
			VALUES ($1, $2, 'system', 'An event.', $3, $4::jsonb, $5, $6, $7) RETURNING id`,
			task, alice, name, data, author, session, minute(at))
	}
	event(5, "joined", `{"cause": "launch", "session_id": `+itoa64(left)+`}`, nil, nil)
	event(10, "invited", `{"cause": "requested", "reason": "A private text."}`, &worker, &top)
	run(`INSERT INTO breadcrumbs (to_agent, thread_id, kind, line, from_agent, created_at) VALUES ($1, $2, 'invitation', 'Come in.', $3, $4)`, person, task, worker, minute(10))
	event(11, "removed", `{"cause": "requested"}`, &worker, &top)
	event(12, "removed", `{"cause": "session_ended"}`, nil, nil)
	event(13, "renamed", `{}`, nil, nil)
	event(14, "goal", `{"confirmed": true}`, &worker, &top)
	deck := one(`INSERT INTO decks (thread_id, title, owner_agent, nature) VALUES ($1, 'One choice', $2, 'decide') RETURNING id`, task, worker)
	event(15, "document", `{"action": "ready", "deck": true, "title": "A private text.", "document_id": `+itoa64(deck)+`}`, &worker, &left)
	event(50, "closed_no_agent", `{}`, nil, nil)

	request := func(at int, asked int64, askedSession *int64) int64 {
		t.Helper()
		id := one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
			VALUES ($1, $2, 'request', $3, $4, 'A request.', $5) RETURNING id`, task, alice, worker, top, minute(at))
		run(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3)`, id, asked, askedSession)
		return id
	}
	done := request(20, worker, &left)
	run(`UPDATE request_statuses SET done_at = $2, result = 'Done.' WHERE message_id = $1`, done, minute(25))
	question := request(21, person, nil)
	run(`UPDATE messages SET answered_at = $2, answered_by = $3 WHERE id = $1`, question, minute(31), person)
	withdrawn := request(22, person, nil)
	run(`UPDATE messages SET withdrawn_at = $2, withdrawn_by = $3 WHERE id = $1`, withdrawn, minute(23), worker)
	run(`INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, set_by_session, set_at)
		VALUES ($1, 1, 'Look again.', $2, $2, $2, $3, $4, $5)`, task, minute(90), worker, top, minute(30))

	organization := one(`INSERT INTO organizations (name) VALUES ('One organization') RETURNING id`)
	team := one(`INSERT INTO teams (organization_id, name) VALUES ($1, 'One team') RETURNING id`, organization)
	hall := one(`INSERT INTO threads (subject, created_by, created_at, last_activity_at, scope, team_id) VALUES ('The hall', $1, $2, $2, 'team', $3) RETURNING id`, person, minute(2), team)
	announcement := one(`INSERT INTO messages (thread_id, team_id, kind, author_agent, content, created_at) VALUES ($1, $2, 'request', $3, 'Who can help?', $4) RETURNING id`, hall, team, person, minute(2))
	run(`INSERT INTO announcements (message_id, team_id) VALUES ($1, $2)`, announcement, team)
	run(`INSERT INTO announcement_takes (message_id, agent_id, session_id, liaison_thread_id) VALUES ($1, $2, $3, $4)`, announcement, worker, top, liaison)

	activity, err := postgres.NewStructureReplayRepo(pool).RecordedActivity(ctx, []string{"top01"}, start, minute(600))
	if err != nil {
		t.Fatalf("read the activity: %v", err)
	}

	wantThreads := []domain.RecordedThread{{ID: task}, {ID: liaison, IsLiaison: true}, {ID: hall}}
	if !slices.Equal(activity.Threads, wantThreads) {
		t.Errorf("threads = %+v, want %+v", activity.Threads, wantThreads)
	}
	type sessionFacts struct {
		id, lineage, launchedBy int64
		asked                   time.Time
		end                     domain.SessionEndReason
	}
	var sessions []sessionFacts
	for _, read := range activity.Sessions {
		sessions = append(sessions, sessionFacts{read.ID, read.Lineage, read.LaunchedBy, read.AskedAt.UTC(), read.EndReason})
	}
	if want := []sessionFacts{
		{top, -top, 0, minute(-60), ""}, {left, lineage, top, minute(4), apiv3.SessionEndHandoff}, {relay, lineage, 0, minute(40), ""},
	}; !slices.Equal(sessions, want) {
		t.Errorf("sessions = %+v, want %+v", sessions, want)
	}

	byTop, byLeft, toPerson := domain.RecordedActor{Agent: worker, Session: top}, domain.RecordedActor{Agent: worker, Session: left}, domain.RecordedActor{Agent: person}
	var gestures []domain.RecordedGesture
	for _, gesture := range activity.Gestures {
		if gesture.Thread == task {
			gesture.At = gesture.At.UTC()
			gestures = append(gestures, gesture)
		}
	}
	want := []domain.RecordedGesture{
		{At: minute(1), Kind: domain.StructureGestureOpenThread, By: byTop, Named: []domain.RecordedActor{byTop}},
		{At: minute(5), Kind: domain.StructureGestureEnterThread, Target: domain.RecordedActor{Session: left}, IsAutomatic: true},
		{At: minute(10), Kind: domain.StructureGestureEnterThread, By: byTop, Target: toPerson},
		{At: minute(11), Kind: domain.StructureGestureLeaveThread, By: byTop},
		{At: minute(13), Kind: domain.StructureGestureRenameThread},
		{At: minute(50), Kind: domain.StructureGestureCloseThread, IsAutomatic: true},
		{At: minute(3), Kind: domain.StructureGestureLaunchSession, By: byTop, Target: domain.RecordedActor{Session: left}, Level: domain.CognitiveLevelAdvanced},
		{At: minute(30), Kind: domain.StructureGestureWake, By: byTop},
		{At: minute(21), Kind: domain.StructureGestureQuestionOwner, By: byTop, Target: toPerson},
		{At: minute(22), Kind: domain.StructureGestureQuestionOwner, By: byTop, Target: toPerson},
		{At: minute(15), Kind: domain.StructureGestureQuestionOwner, By: byLeft, Target: toPerson},
	}
	for index := range want {
		want[index].Thread = task
	}
	if !reflect.DeepEqual(gestures, want) {
		t.Errorf("gestures =\n%+v\nwant\n%+v", gestures, want)
	}

	var delays []time.Duration
	for _, read := range activity.Requests {
		if read.Thread == task && read.AnsweredAt != nil {
			delays = append(delays, read.AnsweredAt.Sub(read.AskedAt))
		}
	}
	if want := []time.Duration{5 * time.Minute, 10 * time.Minute}; !slices.Equal(delays, want) {
		t.Errorf("delays = %v, want %v, without the withdrawn question", delays, want)
	}
}

func TestRecordedActivityReadsLevelChanges(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	start := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	alice := one(`INSERT INTO users (login, display_name, email) VALUES ('alice', 'Alice', 'alice@example.test') RETURNING id`)
	machine := one(`INSERT INTO machines (name, owner_user_id, kind) VALUES ('laptop', $1, 'machine') RETURNING id`, alice)
	worker := one(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'worker', 'tool-a', 'demo') RETURNING id`, machine)
	for model, rank := range map[string]int{"model-a": domain.StandardRank, "model-b": domain.ExpertRank} {
		one(`INSERT INTO user_level_model_choices (owner_user_id, tool, provider, level_rank, model_id) VALUES ($1, 'tool-a', '', $2, $3) RETURNING owner_user_id`, alice, rank, model)
	}
	session := func(code, model string, minutes int) int64 {
		t.Helper()
		return one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, model) VALUES ($1, $2, 'cli', 'poll', $3, $4) RETURNING id`,
			worker, code, start.Add(time.Duration(minutes)*time.Minute), model)
	}
	before, after := session("left1", "model-a", 0), session("left2", "model-b", 10)
	handoff := `INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_agent_id, requester_session_id, requester_handle,
			handoff_note, successor_session_id, requested_at, done_at, trigger_kind)
		VALUES ($1, $2, 'done', 'agent', $2, $1, 'worker@laptop', 'A note.', $3, $4, $4, $5) RETURNING id`
	one(handoff, before, worker, after, start.Add(9*time.Minute), "manual")
	one(handoff, before, worker, after, start.Add(8*time.Minute), "auto")
	one(`INSERT INTO actions (type, target_session_id, requester_kind, requester_agent_id, requester_session_id, requester_handle, depth, state, parameters, requested_at)
		VALUES ($4, $1, 'agent', $2, $1, 'worker@laptop', 1, 'done', '{"reasoning": "low", "brief": "A private text."}'::jsonb, $3) RETURNING id`,
		after, worker, start.Add(12*time.Minute), domain.ActionTypeSessionEffortSet)

	activity, err := postgres.NewStructureReplayRepo(pool).RecordedActivity(ctx, []string{"left1"}, start, start.Add(time.Hour))
	if err != nil {
		t.Fatalf("read the activity: %v", err)
	}
	if levels := []domain.CognitiveLevel{activity.Sessions[0].Level, activity.Sessions[1].Level}; !slices.Equal(levels, []domain.CognitiveLevel{domain.CognitiveLevelStandard, domain.CognitiveLevelExpert}) {
		t.Errorf("levels = %v, want those the owner chose for each model", levels)
	}
	if relays := []bool{activity.Sessions[0].HasRelay, activity.Sessions[1].HasRelay}; !slices.Equal(relays, []bool{true, false}) {
		t.Errorf("relays = %v, want only the session that was handed over", relays)
	}
	var changed []int64
	for _, gesture := range activity.Gestures {
		if gesture.Kind == domain.StructureGestureChangeLevel && gesture.Level == domain.CognitiveLevelExpert {
			changed = append(changed, gesture.Target.Session)
		}
	}
	if want := []int64{before, after}; !slices.Equal(changed, want) {
		t.Errorf("level changes of sessions %v, want the handoff asked by hand then the effort: %v", changed, want)
	}
}
