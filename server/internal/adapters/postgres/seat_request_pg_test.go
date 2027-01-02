package postgres_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (bench *structureBench) announces(session, message int64, minutes int) error {
	bench.t.Helper()
	actor := domain.Actor{Kind: domain.ActorSession, UserID: bench.user, AgentID: bench.claude, SessionID: session}
	_, err := bench.messaging().UpdateRequestStatus(bench.ctx, actor, messagingapp.UpdateRequestStatusInput{
		MessageID: message, State: domain.RequestStateInProgress, ETAMinutes: &minutes,
	})
	return err
}

func TestADurationIsAnnouncedOncePerRequestOfASeatPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(ledPlan(true), nil)
	lead, desk, outside := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ddddd")
	bench.hold(crew, "lead", lead)
	bench.hold(crew, "desk", desk)
	thread := bench.personal()
	for _, session := range []int64{desk, outside} {
		pgExec(t, bench.ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`, thread, bench.claude, session, bench.now)
	}
	ofSeat, noSeat := bench.asked(thread, nil, desk), bench.asked(thread, nil, outside)
	pgExec(t, bench.ctx, bench.pool, `UPDATE request_statuses SET started_at = $2 WHERE message_id = ANY($1::bigint[])`, []int64{ofSeat, noSeat}, bench.now.Add(-time.Hour))

	waiting, err := bench.messages().ListOpenSeatRequests(bench.ctx, desk)
	if err != nil || len(waiting) != 1 || waiting[0].MessageID != ofSeat || waiting[0].ThreadID != thread {
		t.Errorf("what waits for the desk = %+v, %v", waiting, err)
	}
	if free, err := bench.messages().ListOpenSeatRequests(bench.ctx, outside); err != nil || len(free) != 0 {
		t.Errorf("without a seat, nothing is listed: %+v, %v", free, err)
	}

	for _, minutes := range []int{60, 90} {
		if err := bench.announces(outside, noSeat, minutes); err != nil {
			t.Errorf("without a seat, %d minutes are announced as before: %v", minutes, err)
		}
	}
	var refusal *domain.Refusal
	if err := bench.announces(desk, ofSeat, 60); err != nil {
		t.Fatalf("the first announcement: %v", err)
	}
	if err := bench.announces(desk, ofSeat, 90); !errors.As(err, &refusal) {
		t.Errorf("the second announcement gives %v, want a refusal", err)
	}
	for message, want := range map[int64]int64{ofSeat: 1, noSeat: 0} {
		if moved := bench.id(`SELECT count(*) FROM request_statuses WHERE message_id = $1 AND started_at > $2`, message, bench.now.Add(-time.Hour)); moved != want {
			t.Errorf("request %d: %d counted from the announcement, want %d", message, moved, want)
		}
	}
	bench.close(desk, apiv3.SessionEndStopRequested)
	pgExec(t, bench.ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4) ON CONFLICT DO NOTHING`, thread, bench.claude, lead, bench.now)
	if err := bench.announces(lead, ofSeat, 30); !errors.As(err, &refusal) {
		t.Errorf("whoever takes it over announces again: %v", err)
	}
}

func (bench *structureBench) createRequest(thread int64, session *int64) (int64, domain.RequestStatus) {
	bench.t.Helper()
	message := bench.id(`INSERT INTO messages (thread_id, owner_user_id, team_id, kind, author_agent, content, created_at)
		SELECT id, owner_user_id, team_id, 'request', $2::bigint, 'please', $3::timestamptz FROM threads WHERE id = $1 RETURNING id`, thread, bench.gemini, bench.now)
	status, err := bench.messages().CreateRequestStatus(bench.ctx, domain.RequestStatus{
		MessageID: message, AgentID: bench.claude, SessionID: session,
	})
	if err != nil {
		bench.t.Fatalf("create request status: %v", err)
	}
	return message, status
}

func (bench *structureBench) seatWaitRow(statusID int64) (int64, string, time.Time, bool) {
	bench.t.Helper()
	var crewID int64
	var seat string
	var askedAt time.Time
	err := bench.pool.QueryRow(bench.ctx, `SELECT crew_id, COALESCE(seat_key, ''), asked_at FROM seat_waits WHERE request_status_id = $1`, statusID).Scan(&crewID, &seat, &askedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", time.Time{}, false
	}
	if err != nil {
		bench.t.Fatalf("read seat_waits for request status %d: %v", statusID, err)
	}
	return crewID, seat, askedAt, true
}

func TestARequestKeepsTheSeatThatReceivedItPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	plan := ledPlan(true)
	review := plan.Seats[1]
	review.Key, review.Name, review.AnswerWithin = "review", "Review", domain.PlanDuration(6*time.Hour)
	plan.Seats = append(plan.Seats, review)
	plan.Threads[0].Participants = append(plan.Threads[0].Participants, domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: "review", Entry: domain.PlanParticipantPresent})
	crew := bench.install(plan, nil)
	removedCrew := bench.install(ledPlan(true), nil)
	lead, mover, leaver, outside, inRemoved := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc"), bench.declare("ddddd"), bench.declare("eeeee")
	bench.hold(crew, "lead", lead)
	moverHold := bench.hold(crew, "desk", mover)
	leaverHold := bench.hold(crew, "desk", leaver)
	bench.hold(removedCrew, "desk", inRemoved)
	pgExec(t, bench.ctx, bench.pool, `UPDATE crews SET removed_at = $2 WHERE id = $1`, removedCrew, bench.now)

	thread := bench.personal()
	toMover, moverStatus := bench.createRequest(thread, &mover)
	toLeaver, leaverStatus := bench.createRequest(thread, &leaver)
	noSeat, noSeatStatus := bench.createRequest(thread, &outside)
	ofRemoved, removedStatus := bench.createRequest(thread, &inRemoved)
	_, agentWideStatus := bench.createRequest(thread, nil)

	for name, statusID := range map[string]int64{"mover": moverStatus.ID, "leaver": leaverStatus.ID} {
		gotCrew, gotSeat, gotAsked, ok := bench.seatWaitRow(statusID)
		if !ok || gotCrew != crew || gotSeat != "desk" || !gotAsked.Equal(bench.now) {
			t.Errorf("%s wait = (%d, %q, %v, %t), want (%d, desk, %v, true)", name, gotCrew, gotSeat, gotAsked, ok, crew, bench.now)
		}
	}
	for name, statusID := range map[string]int64{"unseated": noSeatStatus.ID, "removed crew": removedStatus.ID, "agent wide": agentWideStatus.ID} {
		if _, _, _, ok := bench.seatWaitRow(statusID); ok {
			t.Errorf("%s unexpectedly wrote a seat_waits row", name)
		}
	}

	later := bench.now.Add(10 * time.Minute)
	pgExec(t, bench.ctx, bench.pool, `UPDATE seat_holds SET ended_at = $2, end_reason = $3 WHERE id = ANY($1::bigint[])`,
		[]int64{moverHold, leaverHold}, later, string(domain.SeatHoldFreedByOwner))
	if _, err := bench.crews.HoldSeat(bench.ctx, bench.user, crew, "review", mover, domain.SeatPlacement{ByOwner: true}, later); err != nil {
		t.Fatalf("move to review: %v", err)
	}
	if _, err := bench.messages().CreateRequestStatus(bench.ctx, domain.RequestStatus{MessageID: toMover, AgentID: bench.claude, SessionID: &mover}); err != nil {
		t.Fatalf("upsert request status after move: %v", err)
	}
	if _, gotSeat, gotAsked, ok := bench.seatWaitRow(moverStatus.ID); !ok || gotSeat != "desk" || !gotAsked.Equal(bench.now) {
		t.Errorf("after move + upsert, wait = (%q, %v, %t), want (desk, %v, true)", gotSeat, gotAsked, ok, bench.now)
	}

	if done := bench.followWaits(bench.now.Add(2 * time.Hour)); done != 2 {
		t.Errorf("at 2h from arrival, followed = %d, want 2", done)
	}
	if done := bench.followWaits(bench.now.Add(4 * time.Hour)); done != 2 {
		t.Errorf("at 4h from arrival, followed = %d, want 2", done)
	}
	bench.openAt("mover moved to review, escalates from desk to lead", toMover, lead, true)
	bench.openAt("leaver left desk, escalates from desk to lead", toLeaver, lead, true)
	bench.openAt("unseated request stays untouched", noSeat, outside, true)
	bench.openAt("removed crew request stays untouched", ofRemoved, inRemoved, true)

	pgExec(t, bench.ctx, bench.pool, `UPDATE seat_holds SET ended_at = $2, end_reason = $3 WHERE crew_id = $1 AND ended_at IS NULL`,
		crew, bench.now.Add(5*time.Hour), string(domain.SeatHoldFreedByOwner))
	listed := func(want bool) {
		t.Helper()
		crews, err := bench.crews.ListFollowedCrews(bench.ctx)
		if err != nil {
			t.Fatalf("list followed crews: %v", err)
		}
		found := slices.ContainsFunc(crews, func(item domain.FollowedCrew) bool { return item.ID == crew })
		if found != want {
			t.Errorf("crew %d listed in followed crews = %t, want %t", crew, found, want)
		}
	}
	listed(true)
	pgExec(t, bench.ctx, bench.pool, `UPDATE request_statuses SET done_at = $2, result = 'done' WHERE message_id = ANY($1::bigint[])`,
		[]int64{toMover, toLeaver}, bench.now.Add(5*time.Hour))
	listed(false)
}
