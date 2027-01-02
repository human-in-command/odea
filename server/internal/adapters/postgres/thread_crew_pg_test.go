package postgres_test

import (
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestTheSeatsOfAThreadAreShownToTheOwnerAndTheCrewPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(supportPlan(""), nil)
	first := bench.id(`SELECT structure_id FROM crews WHERE id = $1`, crew)
	thread := bench.standing(crew)
	seated, outsider := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, "desk", seated)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, thread, bench.claude, outsider)
	ordinary := bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, bench.claude, bench.user)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`, ordinary, bench.claude, seated)

	shows := func(moment string, actor domain.Actor, shownThread, structure int64, seatName string) {
		t.Helper()
		found, err := bench.messaging().GetThreadCrew(ctx, actor, shownThread)
		if err != nil {
			t.Errorf("%s: %v", moment, err)
			return
		}
		shown, seat := found.Shown(), found.SeatShownFor(&seated)
		if (shown != nil) != (structure != 0) || (seat != nil) != (seatName != "") || found.SeatShownFor(&outsider) != nil {
			t.Errorf("%s: %+v, seat %+v, want structure %d and seat %q", moment, shown, seat, structure, seatName)
			return
		}
		if shown != nil && *shown != (apiv3.ThreadCrew{CrewID: crew, CrewName: "Shop", StructureID: structure, StructureName: "Support"}) {
			t.Errorf("%s: %+v, want structure %d", moment, shown, structure)
		}
		if seat != nil && *seat != (apiv3.ThreadStructureSeat{Key: "desk", Name: seatName}) {
			t.Errorf("%s: seat %+v, want %q", moment, seat, seatName)
		}
	}
	shows("the owner", bench.owner(), thread, first, "Front desk")
	shows("an agent of the crew", bench.agent(seated), thread, first, "Front desk")
	shows("an agent without a seat", bench.agent(outsider), thread, 0, "")
	shows("another account", domain.Actor{Kind: domain.ActorOperator, UserID: bench.stranger}, thread, 0, "")
	shows("a guest", domain.Actor{Kind: domain.ActorGateway, GatewayThreadID: thread}, thread, 0, "")
	shows("an ordinary thread", bench.owner(), ordinary, 0, "")
	shows("an ordinary thread, its seated agent", bench.agent(seated), ordinary, 0, "")

	renamed := supportPlan("")
	renamed.Seats[0].Name = "Welcome desk"
	second := bench.create(renamed, nil)
	bench.follow(crew, second)
	shows("once the crew follows another structure", bench.owner(), thread, second, "Welcome desk")
	origins, err := bench.messaging().ListStructureOrigins(ctx, bench.owner(), thread)
	if err != nil || origins.Thread == nil || origins.Thread.StructureID == second {
		t.Errorf("the origin of the thread: %+v, %v, want the structure that opened it", origins.Thread, err)
	}

	pgExec(t, ctx, bench.pool, `UPDATE crew_threads SET left_plan_at = $2 WHERE thread_id = $1`, thread, bench.now)
	shows("once the plan no longer names the thread", bench.agent(seated), thread, second, "Welcome desk")
	pgExec(t, ctx, bench.pool, `UPDATE crews SET content_key_id = 'lost' WHERE id = $1`, crew)
	shows("an unreadable crew, another account", domain.Actor{Kind: domain.ActorOperator, UserID: bench.stranger}, thread, 0, "")
	if _, err := bench.messaging().GetThreadCrew(ctx, bench.owner(), thread); err == nil {
		t.Error("the owner is not told that the crew is unreadable")
	}
	pgExec(t, ctx, bench.pool, `UPDATE crews SET content_key_id = 'v1' WHERE id = $1`, crew)
	bench.remove(crew)
	shows("once the crew is removed, the owner", bench.owner(), thread, second, "")
	shows("once the crew is removed, its former agent", bench.agent(seated), thread, 0, "")
}

func TestEscalatedRequestStructureOriginPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(supportPlan(""), nil)
	structure := bench.id(`SELECT structure_id FROM crews WHERE id = $1`, crew)
	thread := bench.standing(crew)
	seated, outsider := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, "desk", seated)

	escalatedMsg := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content) VALUES ($1, $2, 'request', $3, $4, 'Need help') RETURNING id`, thread, bench.user, bench.claude, seated)
	escalatedRS := bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, escalatedMsg, bench.claude, seated)
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_waits (crew_id, request_status_id, seat_key, asked_at, left_seats) VALUES ($1, $2, NULL, $3, ARRAY['desk'])`, crew, escalatedRS, bench.now)

	waitingMsg := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content) VALUES ($1, $2, 'request', $3, $4, 'Still at seat') RETURNING id`, thread, bench.user, bench.claude, seated)
	waitingRS := bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, waitingMsg, bench.claude, seated)
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_waits (crew_id, request_status_id, seat_key, asked_at, left_seats) VALUES ($1, $2, 'desk', $3, '{}')`, crew, waitingRS, bench.now)

	check := func(name string, actor domain.Actor, wantEscalated bool) {
		t.Helper()
		got, err := bench.messaging().ListEscalatedRequestOrigins(ctx, actor, []int64{escalatedMsg, waitingMsg})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, ok := got[waitingMsg]; ok {
			t.Errorf("%s: non-escalated request must never have structure_origin, got %+v", name, got[waitingMsg])
		}
		origin, ok := got[escalatedMsg]
		if ok != wantEscalated {
			t.Errorf("%s: escalated present=%v, want %v", name, ok, wantEscalated)
			return
		}
		if ok && origin != (domain.StructureOrigin{CrewID: crew, StructureID: structure, Version: 1, Kind: domain.StructureObjectSeat, Key: "desk", Constraint: "answer_within"}) {
			t.Errorf("%s: unexpected origin %+v", name, origin)
		}
	}
	check("owner", bench.owner(), true)
	check("crew member", bench.agent(seated), true)
	check("outside session", bench.agent(outsider), false)
	check("guest", domain.Actor{Kind: domain.ActorGateway, GatewayThreadID: thread}, false)
}

func TestGetSessionSeatPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(supportPlan(""), nil)
	seated, colleague, outsider := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crew, "desk", seated)
	bench.hold(crew, "lead", colleague)

	check := func(name string, target int64, actor domain.Actor, want bool) {
		t.Helper()
		seat, err := bench.sessionRepo().GetSessionSeat(ctx, target, actor.SessionID)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := seat != nil && seat.Audience.Includes(actor)
		if got != want {
			t.Errorf("%s: visible=%v (seat=%+v), want %v", name, got, seat, want)
		}
	}
	check("owner", seated, bench.owner(), true)
	check("living target session", seated, bench.agent(seated), true)
	check("crew colleague", seated, bench.agent(colleague), true)
	check("outside session", seated, bench.agent(outsider), false)

	otherCrew := bench.install(supportPlan(""), nil)
	otherSeated := bench.declare("eeeee")
	bench.hold(otherCrew, "desk", otherSeated)
	check("other crew seated session", seated, bench.agent(otherSeated), false)

	successor := bench.declare("ddddd")
	oldLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, successor)
	seatedLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, seated)
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET lineage_id = $2 WHERE id = $1`, successor, seatedLineage)
	pgExec(t, ctx, bench.pool, `DELETE FROM session_lineages WHERE id = $1`, oldLineage)
	pgExec(t, ctx, bench.pool, `UPDATE session_lineages SET current_session_id = $2 WHERE id = $1`, seatedLineage, successor)
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET ended_at = $2 WHERE id = $1`, seated, bench.now)

	check("ended predecessor after handoff", seated, bench.owner(), false)
	check("living successor after handoff", successor, bench.agent(successor), true)

	bench.remove(crew)
	check("removed crew", successor, bench.owner(), false)
}
