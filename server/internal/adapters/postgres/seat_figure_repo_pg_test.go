package postgres_test

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestTheFiguresOfAStructureComeFromDatedGesturesPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(supportPlan(""), nil)
	structure := bench.id(`SELECT structure_id FROM crews WHERE id = $1`, crew)
	thread := bench.standing(crew)
	holder := bench.declare("aaaaa")
	bench.hold(crew, "desk", holder)
	asked := func(answeredAfter time.Duration) {
		t.Helper()
		message := bench.id(`INSERT INTO messages (thread_id, author_agent, kind, content, owner_user_id, created_at)
			VALUES ($1, $2, 'request', 'Answer the customer', $3, $4) RETURNING id`, thread, bench.gemini, bench.user, bench.now.Add(time.Minute))
		status := bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, message, bench.claude, holder)
		if answeredAfter > 0 {
			pgExec(t, ctx, bench.pool, `UPDATE request_statuses SET done_at = $2, result = 'done' WHERE id = $1`, status, bench.now.Add(time.Minute+answeredAfter))
		}
	}
	asked(10 * time.Minute)
	asked(0)
	if _, err := bench.ownerLaunch(crew, bench.ownerAction(), "desk"); err != nil {
		t.Fatal(err)
	}
	pgExec(t, ctx, bench.pool, `UPDATE structure_change_crews SET mode = 'block', settled_at = $2 WHERE crew_id = $1`, crew, bench.now)
	observed := `INSERT INTO structure_observations (crew_id, structure_id, version_number, gesture, verdict, reason, author_party, author_seat_key, created_at)
		VALUES ($1, $2, 1, $3, 'no', 'forbidden', 'seat', 'desk', $4)`
	pgExec(t, ctx, bench.pool, observed, crew, structure, "close_thread", bench.now.Add(time.Minute))
	pgExec(t, ctx, bench.pool, observed, crew, structure, "launch_session", bench.now.Add(time.Minute))
	pgExec(t, ctx, bench.pool, observed, crew, structure, "reply", bench.now.Add(time.Minute))
	pgExec(t, ctx, bench.pool, observed, crew, structure, "close_thread", bench.now.Add(-time.Minute))
	dropped := bench.id(`INSERT INTO structure_changes (structure_id, version_number, gesture) VALUES ($1, 1, 'switch_mode') RETURNING id`, structure)
	pgExec(t, ctx, bench.pool, `INSERT INTO structure_change_crews (change_id, crew_id, mode, state, settled_at)
		VALUES ($1, $2, 'observe', 'replaced', $3)`, dropped, crew, bench.now.Add(30*time.Second))

	back := bench.declare("bbbbb")
	bench.hold(crew, "desk", back)
	message := bench.id(`INSERT INTO messages (thread_id, author_agent, kind, content, owner_user_id, created_at)
		VALUES ($1, $2, 'request', 'Call back', $3, $4) RETURNING id`, thread, bench.gemini, bench.user, bench.now.Add(time.Minute))
	pgExec(t, ctx, bench.pool, `INSERT INTO request_statuses (message_id, agent_id, session_id, done_at, result) VALUES ($1, $2, $3, $4, 'done')`,
		message, bench.claude, back, bench.now.Add(20*time.Minute))
	pgExec(t, ctx, bench.pool, `UPDATE seat_holds SET ended_at = $2, end_reason = 'freed_by_owner' WHERE lineage_id = (SELECT lineage_id FROM sessions WHERE id = $1)`, back, bench.now.Add(2*time.Minute))
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_holds (crew_id, seat_key, lineage_id, started_at)
		SELECT $1, 'desk', lineage_id, $3 FROM sessions WHERE id = $2`, crew, back, bench.now.Add(3*time.Minute))

	count := func(ownerUserID int64) domain.SeatFigures {
		t.Helper()
		now := bench.now.Add(time.Hour)
		events, err := bench.crews.ListFigureEvents(ctx, ownerUserID, structure, now.Add(-2*domain.FigurePeriod(domain.FigureDaysWeek)), now)
		if err != nil {
			t.Fatal(err)
		}
		return domain.CountStructureFigures(supportPlan(""), events, domain.FigureDaysWeek, now).Seats[0]
	}
	desk := count(bench.user)
	want := domain.PeriodFigures{Requests: 3, Answers: 2, Launches: 1, Refusals: 2}
	if desk.Current != want || desk.Agents != 2 || desk.Waiting != 1 {
		t.Errorf("the desk: %+v, want %+v, two agents and one waiting request", desk, want)
	}
	if other := count(bench.stranger); other.Agents != 0 || other.Current != (domain.PeriodFigures{}) {
		t.Errorf("another account reads %+v", other)
	}
}
