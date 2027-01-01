package postgres_test

import (
	"slices"
	"testing"

	"odea/server/internal/domain"
)

func TestOnlyOpenRequestsOfAllowedThreadsGoUpPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	lead, first, second := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crew, "lead", lead)
	bench.hold(crew, "desk", first)
	bench.hold(crew, "desk", second)
	team := bench.id(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Shop team') RETURNING id`,
		bench.id(`INSERT INTO organizations (name) VALUES ('Shops') RETURNING id`))
	personal := `INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ($1, $2, 'personal', $3) RETURNING id`
	shared := `INSERT INTO threads (subject, created_by, scope, team_id) VALUES ($1, $2, 'team', $3) RETURNING id`
	own, foreign := bench.id(personal, "Invoice", bench.claude, bench.user), bench.id(personal, "Abroad", bench.claude, bench.stranger)
	hall, joined := bench.id(shared, "Hall", bench.claude, team), bench.id(shared, "Desk hall", bench.claude, team)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, joined, bench.claude, lead)

	request := func(thread int64, mode string, author any, sessions ...int64) int64 {
		asked := bench.id(`INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, author_session, content, answer_mode)
			SELECT id, owner_user_id, team_id, 'request', $2::bigint, $3::bigint, 'please', $4::text FROM threads WHERE id = $1 RETURNING id`, thread, bench.gemini, author, mode)
		for _, session := range sessions {
			bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, asked, bench.claude, session)
		}
		return asked
	}
	done := func(message, session int64) {
		pgExec(t, ctx, bench.pool, `UPDATE request_statuses SET done_at = now(), result = 'done' WHERE message_id = $1 AND session_id = $2`, message, session)
	}
	simple, abroad := request(own, "any", nil, first), request(foreign, "any", nil, first)
	inHall, inJoined := request(hall, "any", nil, first), request(joined, "any", nil, first)
	both, half := request(own, "each", nil, first, second), request(own, "each", nil, first, second)
	answered, asked := request(own, "each", nil, first, lead), request(own, "any", lead, first)
	done(half, first)
	done(answered, lead)

	passed, err := bench.crews.PassRequests(ctx, domain.SeatRequestPass{
		OwnerUserID: bench.user, MessageIDs: []int64{simple, abroad, inHall, inJoined, both, half, answered, asked}, FromSessions: []int64{first, second}, ToSession: lead,
	}, bench.now)
	if want := []int64{simple, inJoined, both, half}; err != nil || !slices.Equal(passed, want) {
		t.Fatalf("passed = %v, %v, want %v", passed, err, want)
	}
	rows := func(name string, message, session int64, isOpen bool, want int64) {
		t.Helper()
		if got := bench.id(`SELECT count(*) FROM request_statuses WHERE message_id = $1 AND session_id = $2 AND (done_at IS NULL) = $3`, message, session, isOpen); got != want {
			t.Errorf("%s: %d rows, want %d", name, got, want)
		}
	}
	rows("one request", simple, lead, true, 1)
	rows("asked from both sessions", both, lead, true, 1)
	rows("asked from both sessions, left behind", both, second, true, 0)
	rows("the half still open", half, lead, true, 1)
	rows("the half already done", half, first, false, 1)
	rows("already answered above", answered, lead, false, 1)
	rows("already answered above, left open", answered, first, true, 1)
	rows("asked by the seat above", asked, first, true, 1)
	for name, message := range map[string]int64{"a thread of another account": abroad, "a thread of a team": inHall} {
		rows(name, message, first, true, 1)
	}
	entered := func(thread int64) int64 {
		return bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, thread, lead)
	}
	if entered(own) != 1 || entered(foreign) != 0 || entered(hall) != 0 || entered(joined) != 1 {
		t.Errorf("the seat above is in: own %d, foreign %d, hall %d, joined %d", entered(own), entered(foreign), entered(hall), entered(joined))
	}
	if again, err := bench.crews.PassRequests(ctx, domain.SeatRequestPass{OwnerUserID: bench.user, MessageIDs: []int64{abroad, inHall}, FromSessions: []int64{first}, ToSession: lead}, bench.now); err != nil || len(again) != 0 {
		t.Errorf("nothing to pass = %v, %v", again, err)
	}
}
