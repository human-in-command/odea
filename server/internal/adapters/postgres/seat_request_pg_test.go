package postgres_test

import (
	"errors"
	"testing"
	"time"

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
