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
	message := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		SELECT id, owner_user_id, 'request', $2::bigint, $3::bigint, 'please', $4::timestamptz FROM threads WHERE id = $1 RETURNING id`, thread, bench.gemini, author, bench.now)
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
	bench.id(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo) VALUES ($1, $2, 'alice', 'human', '') RETURNING id`, bench.machine, bench.user)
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
	bench.told(lead, 3)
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
	message := bench.asked(bench.personal(), nil, first)
	lineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, first)
	moved, err := bench.crews.PassOnRequests(bench.ctx, domain.SeatLeave{CrewID: crew, Lineages: []int64{lineage}, Cause: domain.RequestMoveSeatFreed}, bench.now)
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
