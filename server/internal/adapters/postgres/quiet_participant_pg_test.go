package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	runtimeports "odea/server/internal/ports/runtime"
	workerports "odea/server/internal/ports/worker"
)

type quietBench struct {
	*lineageSeed
	repo   *postgres.OrchestrationRepo
	owner  int64
	writer int64
	reader int64
	thread int64
}

func newQuietBench(t *testing.T) *quietBench {
	t.Helper()
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	bench := &quietBench{lineageSeed: newLineageSeed(t, ctx, pool), repo: postgres.NewOrchestrationRepo(pool)}
	bench.owner = bench.id(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'alice', '', $2) RETURNING id`, bench.machine, bench.user)
	bench.writer = bench.session(bench.gemini, "", nil)
	bench.reader = bench.session(bench.claude, "", nil)
	bench.thread = bench.newThread()
	bench.join(bench.thread, bench.claude, bench.reader, false)
	return bench
}

func (bench *quietBench) newThread() int64 {
	return bench.id(`INSERT INTO threads (subject, created_by, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Standing thread', $1, $2, 'open', 'personal', $3, $2) RETURNING id`, bench.gemini, bench.now, bench.user)
}

func (bench *quietBench) join(thread, agent, session int64, isWokenByAll bool) {
	bench.id(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, woken_by_all) VALUES ($1, $2, $3, 'member', $4) RETURNING id`, thread, agent, session, isWokenByAll)
}

func (bench *quietBench) post(thread int64, kind string, replyTo *int64) int64 {
	return bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, reply_to, created_at)
		VALUES ($1, $2, $3, $4, $5, 'hello', $6, $7) RETURNING id`, thread, bench.user, kind, bench.gemini, bench.writer, replyTo, bench.now)
}

func (bench *quietBench) request() int64 {
	message := bench.post(bench.thread, "request", nil)
	bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, message, bench.claude, bench.reader)
	return message
}

func (bench *quietBench) system(event, data string) int64 {
	return bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, content, event, event_data, created_at)
		VALUES ($1, $2, 'system', 'line', $3, $4::jsonb, $5) RETURNING id`, bench.thread, bench.user, event, data, bench.now)
}

func (bench *quietBench) delivered(session int64) []int64 {
	bench.t.Helper()
	state, err := bench.repo.GetDeliverySessionState(bench.ctx, session)
	if err != nil {
		bench.t.Fatalf("read the session: %v", err)
	}
	items, err := bench.repo.FetchUndeliveredItems(bench.ctx, state, state.InboxMsgCursor, state.InboxBCCursor, 50)
	if err != nil {
		bench.t.Fatalf("fetch: %v", err)
	}
	pending, err := bench.repo.ListSessionsMaybePending(bench.ctx, []runtimeports.DeliveryProbe{
		{SessionID: session, AgentID: state.AgentID, AfterMsgID: state.InboxMsgCursor, AfterBCID: state.InboxBCCursor},
	})
	if err != nil {
		bench.t.Fatalf("probe: %v", err)
	}
	if len(items) > 0 && !pending[session] {
		bench.t.Error("the probe leaves out a session that has something to receive")
	}
	var ids []int64
	for _, item := range items {
		ids = append(ids, item.MessageID)
	}
	return ids
}

func (bench *quietBench) expect(name string, session int64, want ...int64) {
	bench.t.Helper()
	if got := bench.delivered(session); !slices.Equal(got, want) {
		bench.t.Errorf("%s: delivered %v, want %v", name, got, want)
	}
}

func (bench *quietBench) ack(session, upto int64) {
	bench.t.Helper()
	if _, _, err := bench.repo.AdvanceDeliveryCursor(bench.ctx, session, upto, 0, domain.WakeModePush, bench.now); err != nil {
		bench.t.Fatalf("ack: %v", err)
	}
}

func TestAQuietMessageIsDeliveredWithTheNextOneThatCallsPG17(t *testing.T) {
	bench := newQuietBench(t)
	first, second := bench.post(bench.thread, "message", nil), bench.post(bench.thread, "message", nil)
	bench.expect("ordinary messages", bench.reader)
	asked := bench.request()
	bench.expect("a request", bench.reader, first, second, asked)
	bench.ack(bench.reader, asked)
	bench.expect("once received", bench.reader)

	held := bench.post(bench.thread, "message", nil)
	elsewhere := bench.newThread()
	bench.join(elsewhere, bench.claude, bench.reader, true)
	other := bench.post(elsewhere, "message", nil)
	bench.expect("a message of an ordinary thread", bench.reader, held, other)
	bench.ack(bench.reader, other)
	bench.expect("nothing skipped nor sent twice", bench.reader)
}

func TestARequestIsNotHiddenBehindQuietMessagesPG17(t *testing.T) {
	bench := newQuietBench(t)
	var want []int64
	for range 60 {
		want = append(want, bench.post(bench.thread, "message", nil))
	}
	bench.expect("sixty ordinary messages", bench.reader)
	bench.expect("a request behind them", bench.reader, append(want, bench.request())...)
}

func TestWhatCallsAQuietParticipantPG17(t *testing.T) {
	for name, example := range map[string]struct {
		post func(*quietBench) int64
		want bool
	}{
		"an answer to another's message": {func(bench *quietBench) int64 {
			theirs := bench.post(bench.newThread(), "message", nil)
			return bench.post(bench.thread, "message", &theirs)
		}, false},
		"an answer to its message": {func(bench *quietBench) int64 {
			mine := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content) VALUES ($1, $2, 'message', $3, $4, 'mine') RETURNING id`, bench.thread, bench.user, bench.claude, bench.reader)
			return bench.post(bench.thread, "message", &mine)
		}, true},
		"its owner": {func(bench *quietBench) int64 {
			return bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content) VALUES ($1, $2, 'message', $3, 'hello') RETURNING id`, bench.thread, bench.user, bench.owner)
		}, true},
		"another person": {func(bench *quietBench) int64 {
			person := bench.id(`INSERT INTO users (login, display_name, email) VALUES ('bob', 'Bob', 'bob@example.test') RETURNING id`)
			writer := bench.id(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'bob', '', $2) RETURNING id`, bench.machine, person)
			return bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content) VALUES ($1, $2, 'message', $3, 'hello') RETURNING id`, bench.thread, bench.user, writer)
		}, false},
		"a wake-up that rings": {func(bench *quietBench) int64 {
			return bench.system("wake", `{"what":"occurrence","number":1}`)
		}, true},
		"a document line": {func(bench *quietBench) int64 {
			return bench.system("document", `{"action":"ready","title":"Plan"}`)
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			bench := newQuietBench(t)
			if message := example.post(bench); example.want {
				bench.expect(name, bench.reader, message)
			} else {
				bench.expect(name, bench.reader)
			}
		})
	}
}

func TestTheOwnerOfTheThreadCallsTheAgentOfAnotherAccountPG17(t *testing.T) {
	bench := newQuietBench(t)
	person := bench.id(`INSERT INTO users (login, display_name, email) VALUES ('bob', 'Bob', 'bob@example.test') RETURNING id`)
	machine := bench.id(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box-bob', 'machine') RETURNING id`, person)
	agent := bench.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'visitor', 'codex', '') RETURNING id`, machine)
	visitor := bench.session(agent, "", nil)
	bench.join(bench.thread, agent, visitor, false)
	held := bench.post(bench.thread, "message", nil)
	bench.expect("an ordinary message", visitor)
	calling := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content) VALUES ($1, $2, 'message', $3, 'hello') RETURNING id`, bench.thread, bench.user, bench.owner)
	bench.expect("the owner of the thread", visitor, held, calling)
}

func TestAHeldMessageIsNotReportedAsNotReceivedPG17(t *testing.T) {
	bench := newQuietBench(t)
	worker := postgres.NewWorkerRepo(bench.pool)
	lagging := func() []int64 {
		t.Helper()
		found, err := worker.ListMessageNotReceivedCandidates(bench.ctx, bench.now, time.Hour)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		var ids []int64
		for _, candidate := range found {
			ids = append(ids, candidate.LaggingMessageID)
		}
		return ids
	}
	waiting := func() int {
		t.Helper()
		held, err := worker.ListHeldMessages(bench.ctx, bench.user, bench.now.Add(-time.Hour))
		if err != nil {
			t.Fatalf("list held: %v", err)
		}
		return len(held)
	}
	pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET started_at = $1`, bench.now.Add(-2*time.Hour))
	bench.post(bench.thread, "message", nil)
	if got := lagging(); len(got) != 0 || waiting() != 0 {
		t.Errorf("a held message is reported: %v, %d sessions waiting", got, waiting())
	}
	asked := bench.request()
	if got := lagging(); !slices.Equal(got, []int64{asked}) || waiting() != 1 {
		t.Errorf("a request behind it: %v, %d sessions waiting, want %d and 1", got, waiting(), asked)
	}
}

func TestAHandoffKeepsTheHeldMessagesPG17(t *testing.T) {
	bench := newQuietBench(t)
	old := bench.newThread()
	bench.join(old, bench.claude, bench.reader, true)
	pgExec(t, bench.ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, 'member')`, bench.thread, bench.owner)
	wholeAgent := bench.newThread()
	pgExec(t, bench.ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, 'member')`, wholeAgent, bench.claude)
	history := bench.post(wholeAgent, "message", nil)
	bench.ack(bench.reader, history)

	held := bench.post(bench.thread, "message", nil)
	handoff := bench.id(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, handoff_note, requested_at)
		VALUES ($1, $2, 'hibernated', 'operator', 'alice', $3, 'note', $4) RETURNING id`, bench.reader, bench.claude, bench.user, bench.now)
	sleeping := func(want domain.SleepingParticipation) {
		t.Helper()
		if got, err := bench.repo.ReadSleepingParticipation(bench.ctx, bench.thread, handoff); err != nil || got != want {
			t.Errorf("sleeping participation = %q, %v, want %q", got, err, want)
		}
	}
	sleeping(domain.SleepingParticipationQuiet)
	bench.request()
	sleeping(domain.SleepingParticipationQuietCalled)
	pgExec(t, bench.ctx, bench.pool, `UPDATE request_statuses SET done_at = $1, result = 'done'`, bench.now)
	sleeping(domain.SleepingParticipationQuiet)
	if got, err := bench.repo.ReadSleepingParticipation(bench.ctx, old, handoff); err != nil || got != domain.SleepingParticipationOrdinary {
		t.Errorf("the ordinary thread = %q, %v", got, err)
	}

	for range 300 {
		bench.post(bench.newThread(), "message", nil)
	}
	successor := bench.session(bench.claude, "", nil)
	pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET inbox_msg_cursor = (SELECT MAX(id) FROM messages) WHERE id = $1`, successor)
	pgExec(t, bench.ctx, bench.pool, `UPDATE handoffs SET state = 'launch', due_at = $2 WHERE id = $1`, handoff, bench.now)
	done, _, err := bench.repo.CompleteHandoffAttachment(bench.ctx, handoff, bench.reader, bench.claude, successor, "", nil, bench.now)
	if err != nil || !done {
		t.Fatalf("hand over: %v, %v", done, err)
	}
	bench.expect("held for the session before", successor)
	calling := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content) VALUES ($1, $2, 'message', $3, 'hello') RETURNING id`, bench.thread, bench.user, bench.owner)
	got := bench.delivered(successor)
	if !slices.Contains(got, held) || !slices.Contains(got, calling) || slices.Contains(got, history) {
		t.Errorf("after the handoff: %v, want %d and %d without %d", got, held, calling, history)
	}
}

func TestEveryEndOfASessionNotesThatItWasQuietPG17(t *testing.T) {
	for name, remove := range map[string]func(*quietBench) error{
		"no sign of life": func(bench *quietBench) error {
			_, err := postgres.NewWorkerRepo(bench.pool).RemoveExpiredSessionFromThreads(bench.ctx, workerports.ExpiredSession{
				SessionID: bench.reader, AgentID: bench.claude, AgentName: "claude", MachineName: "box",
			}, bench.now)
			return err
		},
		"stopped": func(bench *quietBench) error { return bench.repo.RemoveSessionFromOpenThreads(bench.ctx, bench.reader) },
	} {
		t.Run(name, func(t *testing.T) {
			bench := newQuietBench(t)
			ordinary := bench.newThread()
			bench.join(ordinary, bench.claude, bench.reader, true)
			if err := remove(bench); err != nil {
				t.Fatalf("remove: %v", err)
			}
			if left := bench.id(`SELECT count(*) FROM thread_participants WHERE session_id = $1`, bench.reader); left != 0 {
				t.Errorf("the session still takes part in %d threads", left)
			}
			if noted := bench.id(`SELECT count(*) FROM thread_receipts WHERE session_id = $1 AND thread_id = $2 AND left_quiet`, bench.reader, bench.thread); noted != 1 {
				t.Error("the setting of the quiet thread is lost")
			}
			if noted := bench.id(`SELECT count(*) FROM thread_receipts WHERE session_id = $1 AND thread_id = $2 AND left_quiet`, bench.reader, ordinary); noted != 0 {
				t.Error("the ordinary thread is noted as quiet")
			}
		})
	}
}

func TestQuietParticipantsMigration000172(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000172_")); err != nil {
		t.Fatalf("migrate pre-000172: %v", err)
	}
	bench := &quietBench{lineageSeed: newLineageSeed(t, ctx, pool)}
	thread := bench.newThread()
	kept := bench.id(`INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, 'member') RETURNING id`, thread, bench.claude)
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000172: %v", err)
	}
	body, err := migrations.FS.ReadFile("000172_quiet_participants.sql")
	if err != nil {
		t.Fatalf("read 000172: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	var isWokenByAll bool
	if err := pool.QueryRow(ctx, `SELECT woken_by_all FROM thread_participants WHERE id = $1`, kept).Scan(&isWokenByAll); err != nil || !isWokenByAll {
		t.Errorf("a participant from before is woken by every message = %v, %v", isWokenByAll, err)
	}
}
