package postgres_test

import (
	"log/slog"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

func (bench *structureBench) asked(thread int64, author any, session int64) int64 {
	bench.t.Helper()
	message := bench.id(`INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, author_session, content, created_at)
		SELECT id, owner_user_id, team_id, 'request', $2::bigint, $3::bigint, 'please', $4::timestamptz FROM threads WHERE id = $1 RETURNING id`, thread, bench.gemini, author, bench.now)
	bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, message, bench.claude, session)
	return message
}

func (bench *structureBench) openAt(name string, message, session int64, want bool) {
	bench.t.Helper()
	got := bench.id(`SELECT count(*) FROM request_statuses WHERE message_id = $1 AND COALESCE(session_id, 0) = $2 AND done_at IS NULL AND closed_at IS NULL`, message, session)
	if (got == 1) != want {
		bench.t.Errorf("%s: %d open rows at session %d, want %t", name, got, session, want)
	}
}

func (bench *structureBench) followWaits(now time.Time) int {
	bench.t.Helper()
	works := postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	desk := structuresapp.NewAgreementDesk(postgres.NewTxManager(bench.pool), structuresapp.AgreementStores{
		Agreements: bench.crews, Waits: bench.crews, Relays: bench.crews, Works: works, Crews: bench.crews, Locks: bench.crews, Seats: bench.crews, Callers: bench.crews,
	}, fixedClock{now}, slog.New(slog.DiscardHandler))
	desk.SetGestures(nil, nil, bench.messaging())
	followed, err := structuresapp.NewSeatFollower(bench.crews, works, desk, nil, fixedClock{now}).FollowSeatWaits(bench.ctx)
	if err != nil {
		bench.t.Fatalf("follow the waits: %v", err)
	}
	return followed
}

func (bench *structureBench) personal() int64 {
	bench.t.Helper()
	pgExec(bench.t, bench.ctx, bench.pool, `INSERT INTO agents (machine_id, user_id, name, agent_type, repo)
		SELECT $1::bigint, $2::bigint, 'alice', 'human', '' WHERE NOT EXISTS (SELECT 1 FROM agents WHERE user_id = $2::bigint AND agent_type = 'human')`, bench.machine, bench.user)
	return bench.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Invoice', $1, 'personal', $2) RETURNING id`, bench.gemini, bench.user)
}

func TestTheEndOfASessionPassesItsRequestsOnPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	lead, first, second, outside := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc"), bench.declare("ddddd")
	bench.hold(crew, "lead", lead)
	bench.hold(crew, "desk", first)
	bench.hold(crew, "desk", second)
	thread := bench.personal()
	toDesk, noSeat := bench.asked(thread, nil, first), bench.asked(thread, nil, outside)
	fromLead := bench.asked(thread, lead, first)

	bench.close(first, apiv3.SessionEndStopRequested)
	bench.openAt("a colleague takes it over", toDesk, second, true)
	bench.openAt("a colleague takes over what the lead asked", fromLead, second, true)
	bench.close(outside, apiv3.SessionEndStopRequested)
	bench.openAt("without a seat, it is closed as before", noSeat, outside, false)

	bench.close(second, apiv3.SessionEndStopRequested)
	bench.openAt("then the seat above", toDesk, lead, true)
	bench.openAt("the lead does not answer itself: the request stays open", fromLead, second, true)
	bench.told(lead, 4)
	if alone := bench.id(`SELECT count(*) FROM breadcrumbs WHERE to_session = $1 AND thread_id = $2`, lead, thread); alone != 1 {
		t.Errorf("the lead was told %d times that it is alone in the thread, want 1 beside the 3 lines on its requests", alone)
	}
	if in := bench.id(`SELECT count(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, thread, lead); in != 1 {
		t.Errorf("the lead is %d times in the thread", in)
	}

	bench.close(lead, apiv3.SessionEndStopRequested)
	bench.openAt("at last the owner", toDesk, 0, true)
	if closed := bench.id(`SELECT count(*) FROM request_statuses rs JOIN messages m ON m.id = rs.message_id WHERE m.id = ANY($1::bigint[]) AND rs.closed_at IS NOT NULL`, []int64{toDesk, fromLead}); closed != 0 {
		t.Errorf("%d requests of the crew were closed", closed)
	}
}

func TestARevokedMachinePassesItsRequestsOnPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	first, second := bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crew, "desk", first)
	bench.hold(crew, "lead", second)
	message := bench.asked(bench.personal(), nil, first)
	machine := bench.id(`SELECT machine_id FROM agents WHERE id = $1`, bench.claude)
	machines := postgres.NewMachineRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	if _, err := machines.EndMachineSessions(bench.ctx, machine, apiv3.SessionEndTokenRevoked, bench.now); err != nil {
		t.Fatalf("end the sessions of the machine: %v", err)
	}
	bench.openAt("every seat left at once: the owner", message, 0, true)
}

func TestAFreedSeatLeavesItsRequestsToWhoeverTakesItPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	first, next := bench.declare("bbbbb"), bench.declare("ccccc")
	hold := bench.hold(crew, "desk", first)
	thread := bench.personal()
	message := bench.asked(thread, nil, first)
	lineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, first)
	moved, err := bench.crews.PassOnRequests(bench.ctx, domain.SeatLeave{CrewID: crew, Lineages: []int64{lineage}, Cause: domain.RequestMoveSeatFreed, Threads: []int64{thread}}, bench.now)
	if err != nil || len(moved) != 1 || moved[0].Receiver.Lineage != lineage {
		t.Fatalf("moved = %+v, %v, want the session to keep its request", moved, err)
	}
	pgExec(t, bench.ctx, bench.pool, `UPDATE seat_holds SET ended_at = $2, end_reason = $3 WHERE id = $1`, hold, bench.now, string(domain.SeatHoldFreedByOwner))
	if followed := bench.followWaits(bench.now.Add(time.Minute)); followed != 0 {
		t.Errorf("followed = %d before anybody took the seat", followed)
	}
	bench.hold(crew, "desk", next)
	if followed := bench.followWaits(bench.now.Add(2 * time.Minute)); followed != 1 {
		t.Errorf("followed = %d once the seat is taken again", followed)
	}
	bench.openAt("whoever takes the seat", message, next, true)
}

func TestARequestIsRemindedThenMovesUpToTheOwnerPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	lead, desk, outside := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ddddd")
	bench.hold(crew, "lead", lead)
	bench.hold(crew, "desk", desk)
	thread := bench.personal()
	message, noSeat := bench.asked(thread, nil, desk), bench.asked(thread, nil, outside)
	pgExec(t, bench.ctx, bench.pool, `UPDATE request_statuses SET received_at = $2, received_mode = 'push' WHERE message_id = ANY($1::bigint[])`, []int64{message, noSeat}, bench.now)

	before := bench.now.Add(-time.Hour)
	candidates, err := postgres.NewWorkerRepo(bench.pool).ListRequestFollowupCandidates(bench.ctx, before)
	if err != nil {
		t.Fatalf("list the ordinary reminders: %v", err)
	}
	if !slices.ContainsFunc(candidates, func(found workerports.RequestFollowupCandidate) bool { return found.MessageID == noSeat }) ||
		slices.ContainsFunc(candidates, func(found workerports.RequestFollowupCandidate) bool { return found.MessageID == message }) {
		t.Errorf("the ordinary reminders are for the sessions without a seat: %+v", candidates)
	}

	for _, step := range []struct {
		name   string
		after  time.Duration
		done   int
		holder int64
	}{
		{"before the delay", time.Hour, 0, desk},
		{"the reminder", 2 * time.Hour, 1, desk},
		{"one reminder only", 3 * time.Hour, 0, desk},
		{"up to the lead", 4 * time.Hour, 1, lead},
		{"the delay starts again", 5 * time.Hour, 0, lead},
		{"the lead is reminded", 6 * time.Hour, 1, lead},
		{"up to the owner", 8 * time.Hour, 1, 0},
		{"the owner is the end of the way", 40 * time.Hour, 0, 0},
	} {
		if done := bench.followWaits(bench.now.Add(step.after)); done != step.done {
			t.Errorf("%s: %d followed, want %d", step.name, done, step.done)
		}
		bench.openAt(step.name, message, step.holder, true)
	}
	bench.openAt("without a seat, nothing moves", noSeat, outside, true)
}

func (bench *structureBench) ownerAsked(thread, session int64) int64 {
	bench.t.Helper()
	message := bench.asked(thread, nil, session)
	pgExec(bench.t, bench.ctx, bench.pool, `UPDATE messages SET author_agent = (SELECT id FROM agents WHERE user_id = $2 AND agent_type = 'human') WHERE id = $1`, message, bench.user)
	return message
}

func (bench *structureBench) leftRequests(crew int64) []domain.AttentionRequest {
	bench.t.Helper()
	facts, err := bench.crews.ReadAttentionFacts(bench.ctx, bench.user, crew, bench.now)
	if err != nil {
		bench.t.Fatalf("read what needs attention: %v", err)
	}
	return facts.LeftRequests
}

func TestARequestOfTheOwnerWaitsForWhoeverTakesTheSeatPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	lead, desk, next := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crew, "lead", lead)
	bench.hold(crew, "desk", desk)
	bench.close(lead, apiv3.SessionEndStopRequested)
	message := bench.ownerAsked(bench.personal(), desk)
	bench.close(desk, apiv3.SessionEndStopRequested)
	bench.openAt("the whole crew has gone", message, desk, true)
	if left := bench.leftRequests(crew); len(left) != 1 || left[0].MessageID != message || left[0].Seat != "desk" {
		t.Errorf("left requests = %+v", left)
	}
	if followed := bench.followWaits(bench.now.Add(40 * time.Hour)); followed != 0 {
		t.Errorf("followed = %d while nobody is there", followed)
	}
	bench.hold(crew, "desk", next)
	if followed := bench.followWaits(bench.now.Add(41 * time.Hour)); followed != 1 {
		t.Errorf("followed = %d once the seat is taken", followed)
	}
	bench.openAt("whoever takes the seat", message, next, true)
	if left := bench.leftRequests(crew); len(left) != 0 {
		t.Errorf("left requests = %+v once somebody has it", left)
	}
}

func TestASeatOutOfThePlanHandsWhatAnAgentAskedToTheOwnerPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	desk := bench.declare("bbbbb")
	bench.hold(crew, "desk", desk)
	thread := bench.personal()
	fromOwner, fromAgent := bench.ownerAsked(thread, desk), bench.asked(thread, nil, desk)
	if err := bench.crews.StopSeat(bench.ctx, crew, "desk", "lead", bench.now); err != nil {
		t.Fatalf("stop the seat: %v", err)
	}
	bench.close(desk, apiv3.SessionEndStopRequested)
	bench.openAt("nobody takes over what the owner asked", fromOwner, desk, false)
	bench.openAt("what an agent asked goes to the owner", fromAgent, 0, true)
	bench.closedLines(thread, 1)
}

func (bench *structureBench) shared() int64 {
	bench.t.Helper()
	bench.personal()
	organization := bench.id(`INSERT INTO organizations (name) VALUES ('Shop') RETURNING id`)
	team := bench.id(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Sales') RETURNING id`, organization)
	return bench.id(`INSERT INTO threads (subject, created_by, scope, team_id) VALUES ('Invoice', $1, 'team', $2) RETURNING id`, bench.gemini, team)
}

func (bench *structureBench) closedLines(thread int64, want int64) {
	bench.t.Helper()
	if lines := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'request_unanswered' AND silent`, thread); lines != want {
		bench.t.Errorf("%d silent lines say that a request is closed, want %d", lines, want)
	}
}

func TestASeatOutOfThePlanClosesWhatTheOwnerCannotReadPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	desk, asker := bench.declare("bbbbb"), bench.declare("ddddd")
	machine := bench.id(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface) VALUES ('desktop', $1, 'machine', FALSE, FALSE) RETURNING id`, bench.stranger)
	visitor := bench.session(bench.id(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'web-visitor', 'claude-code', 'web') RETURNING id`, machine), "", nil)
	bench.hold(crew, "desk", desk)
	thread := bench.shared()
	message, fromElsewhere := bench.asked(thread, asker, desk), bench.asked(thread, visitor, desk)
	if err := bench.crews.StopSeat(bench.ctx, crew, "desk", "lead", bench.now); err != nil {
		t.Fatalf("stop the seat: %v", err)
	}
	bench.close(desk, apiv3.SessionEndStopRequested)
	bench.openAt("the owner is not in the thread", message, desk, false)
	bench.openAt("nor for what another account asked", fromElsewhere, desk, false)
	bench.closedLines(thread, 2)
	bench.told(asker, 1)
	bench.told(visitor, 0)
}

func TestAnEmptySeatOutOfThePlanPassesOrClosesItsRequestOncePG(t *testing.T) {
	for _, isOwnerThere := range []bool{false, true} {
		_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
		crew := bench.install(ledPlan(true), nil)
		desk, asker := bench.declare("bbbbb"), bench.declare("ddddd")
		bench.hold(crew, "desk", desk)
		thread := bench.shared()
		message := bench.asked(thread, asker, desk)
		bench.close(desk, apiv3.SessionEndStopRequested)
		bench.openAt("the seat is empty, and still in the plan", message, desk, true)
		if isOwnerThere {
			pgExec(t, bench.ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, role, joined_at)
				SELECT $1, id, 'member', $3 FROM agents WHERE user_id = $2 AND agent_type = 'human'`, thread, bench.user, bench.now)
		}
		before := bench.id(`SELECT count(*) FROM breadcrumbs WHERE to_session = $1`, asker)
		bench.follow(crew, bench.create(ledPlan(false), nil))
		for turn, want := range []int{1, 0} {
			if followed := bench.followWaits(bench.now.Add(time.Duration(turn+1) * time.Minute)); followed != want {
				t.Errorf("owner there %t, turn %d: %d followed, want %d", isOwnerThere, turn, followed, want)
			}
		}
		bench.told(asker, int(before)+1)
		bench.openAt("no longer at the session that ended", message, desk, false)
		bench.openAt("at the owner, when they can read it", message, 0, isOwnerThere)
		if isOwnerThere {
			bench.closedLines(thread, 0)
		} else {
			bench.closedLines(thread, 1)
		}
	}
}

func TestAnUnansweredAgreementGoesUpPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	lead, asker := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, "lead", lead)
	bench.hold(crew, "desk", asker)
	waiting := (&observingBench{structureBench: bench}).keep(crew, 0, asker, domain.CrewMember{Party: domain.PlanPartySeat, Seat: "lead"}).ID
	for _, step := range []struct {
		name     string
		after    time.Duration
		followed int
		told     int
		seat     domain.SeatKey
	}{
		{"never told: told at once", time.Minute, 1, 1, "lead"},
		{"the reminder", 2 * time.Hour, 1, 2, "lead"},
		{"the owner", 4 * time.Hour, 1, 3, ""},
		{"the end of the way", 40 * time.Hour, 0, 3, ""},
	} {
		if followed := bench.followWaits(bench.now.Add(step.after)); followed != step.followed {
			t.Errorf("%s: %d followed, want %d", step.name, followed, step.followed)
		}
		bench.told(lead, step.told)
		if found, err := bench.crews.FindAgreement(bench.ctx, waiting); err != nil || found.Approver.Seat != step.seat || found.State != domain.CrewAgreementPending {
			t.Errorf("%s: %+v, %v", step.name, found, err)
		}
	}
}
