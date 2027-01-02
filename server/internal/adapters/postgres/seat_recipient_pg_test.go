package postgres_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (bench *addressBench) request(writer domain.Actor, thread int64, replyTo *int64, recipients ...string) (int64, error) {
	bench.t.Helper()
	message, err := bench.templates().PostMessage(bench.ctx, writer, messagingapp.PostMessageInput{
		ThreadID: thread, Content: "Is it right?", IsRequest: true, RequestRecipients: recipients, ReplyTo: replyTo,
	})
	return message.ID, err
}

func (bench *addressBench) receivers(message int64) []int64 {
	bench.t.Helper()
	rows, err := bench.pool.Query(bench.ctx, `SELECT session_id FROM request_statuses WHERE message_id = $1 AND session_id IS NOT NULL ORDER BY session_id`, message)
	if err != nil {
		bench.t.Fatalf("read who is asked: %v", err)
	}
	defer rows.Close()
	var sessions []int64
	for rows.Next() {
		var session int64
		if err := rows.Scan(&session); err != nil {
			bench.t.Fatalf("read who is asked: %v", err)
		}
		sessions = append(sessions, session)
	}
	return sessions
}

func (bench *addressBench) mustAsk(writer domain.Actor, thread int64, replyTo *int64, recipients ...string) (int64, int64) {
	bench.t.Helper()
	message, err := bench.request(writer, thread, replyTo, recipients...)
	if err != nil {
		bench.t.Fatalf("ask %v: %v", recipients, err)
	}
	sessions := bench.receivers(message)
	if len(sessions) != 1 {
		bench.t.Fatalf("ask %v: sessions %v receive it, want one", recipients, sessions)
	}
	return message, sessions[0]
}

func (bench *addressBench) readTo(session, thread, message int64) {
	bench.t.Helper()
	if err := bench.messages().UpsertThreadReceipt(bench.ctx, domain.ThreadReceipt{
		SessionID: session, ThreadID: thread, ReceivedUpto: message, ReceivedAt: bench.now, Mode: "poll",
	}); err != nil {
		bench.t.Fatalf("read thread %d up to %d for session %d: %v", thread, message, session, err)
	}
}

func TestTwoRequestsToASeatGoToTwoSessionsPG(t *testing.T) {
	_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	daily, desk := bench.standing(bench.crew), bench.agent(bench.desk)
	_, first := bench.mustAsk(desk, daily, nil, bench.address("reader"))
	secondMsg, second := bench.mustAsk(desk, daily, nil, bench.address("reader"))
	readers := []int64{first, second}
	slices.Sort(readers)
	if !slices.Equal(readers, []int64{bench.busyReader, bench.freeReader}) {
		t.Errorf("two requests went to %v, want one for each of %d and %d", readers, bench.busyReader, bench.freeReader)
	}

	bench.readTo(second, daily, secondMsg)
	answer, err := bench.templates().PostMessage(bench.ctx, bench.agent(second), messagingapp.PostMessageInput{ThreadID: daily, Content: "Which till?"})
	if err != nil {
		t.Fatalf("the reader writes: %v", err)
	}
	bench.readTo(bench.desk, daily, answer.ID)
	for range 2 {
		if _, next := bench.mustAsk(desk, daily, &answer.ID, bench.address("reader")); next != second {
			t.Errorf("an answer to session %d went to %d", second, next)
		}
	}
	heir := bench.declare("hhhhh")
	bench.handOver(second, heir)
	if _, next := bench.mustAsk(desk, daily, &answer.ID, bench.address("reader")); next != heir {
		t.Errorf("an answer to a relayed session went to %d, want its relay %d", next, heir)
	}
	if _, next := bench.mustAsk(desk, daily, nil, bench.address("desk")); next != bench.colleague {
		t.Errorf("a request to the seat of the writer went to %d, want its colleague %d", next, bench.colleague)
	}
}

func TestARequestToEveryoneReachesOneSessionOfEachSeatPG(t *testing.T) {
	_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	daily := bench.standing(bench.crew)
	message, err := bench.request(bench.agent(bench.desk), daily, nil)
	if err != nil {
		t.Fatalf("ask everyone: %v", err)
	}
	asked := bench.receivers(message)
	readers := slices.DeleteFunc(slices.Clone(asked), func(session int64) bool { return session != bench.busyReader && session != bench.freeReader })
	if len(asked) != 2 || len(readers) != 1 || !slices.Contains(asked, bench.colleague) {
		t.Errorf("sessions %v are asked, want the colleague %d and one reader", asked, bench.colleague)
	}
}

func TestAColleagueOutOfTheThreadIsNeverAskedPG(t *testing.T) {
	_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	thread := bench.openFrom("plain")
	here := bench.id(`SELECT session_id FROM thread_participants WHERE thread_id = $1 AND session_id IN ($2, $3)`, thread, bench.busyReader, bench.freeReader)
	for range 3 {
		if _, asked := bench.mustAsk(bench.agent(bench.desk), thread, nil, bench.address("reader")); asked != here {
			t.Errorf("session %d is asked, want %d which is in the thread", asked, here)
		}
	}
	if entered := bench.inThread(thread, bench.busyReader, bench.freeReader); entered != 1 {
		t.Errorf("%d readers are in the thread, want one", entered)
	}
	_, err := bench.request(bench.agent(bench.desk), thread, nil, bench.address("desk"))
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeSelfTarget {
		t.Errorf("the writer alone in its seat: %v", err)
	}
}

func TestTheOutsideAsksOnlyAnOpenSeatPG(t *testing.T) {
	_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
	thread := bench.opened()
	if _, asked := bench.mustAsk(bench.outside(), thread, nil, bench.address("desk")); bench.inThread(thread, asked) != 1 {
		t.Errorf("session %d is asked without being in the thread", asked)
	}
	answer := func(address string) string {
		bench.t.Helper()
		_, err := bench.request(bench.outside(), thread, nil, address)
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) {
			bench.t.Fatalf("%s: %v, want a refusal", address, err)
		}
		return strings.ReplaceAll(string(refusal.Code)+refusal.Why+refusal.WhatToDo, address, "")
	}
	missing := answer(domain.SeatAddress(bench.crew+999, "reader"))
	for _, address := range []string{bench.address("reader"), bench.address("lead"), bench.address("nowhere")} {
		if got := answer(address); got != missing {
			t.Errorf("%s answers %q, want %q as for a crew that does not exist", address, got, missing)
		}
	}
}

func TestAnAwakeYoungerBeatsAStoppingOrHibernatedElderPG(t *testing.T) {
	t.Run("hibernated elder on equal load", func(t *testing.T) {
		_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
		daily, desk := bench.standing(bench.crew), bench.agent(bench.desk)
		pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET started_at = $2 WHERE id = $1`, bench.busyReader, bench.now.Add(-time.Hour))
		bench.pending(bench.busyReader, string(domain.HandoffStateHibernated))
		pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET ended_at = $2, end_reason = 'hibernated' WHERE id = $1`, bench.busyReader, bench.now)
		if _, chosen := bench.mustAsk(desk, daily, nil, bench.address("reader")); chosen != bench.freeReader {
			t.Errorf("request to seat went to %d, want awake younger %d", chosen, bench.freeReader)
		}
	})
	t.Run("stopping elder even with fewer open requests", func(t *testing.T) {
		_, bench := newAddressBench(t, domain.PlanCount{Unlimited: true})
		daily, desk := bench.standing(bench.crew), bench.agent(bench.desk)
		pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET started_at = $2 WHERE id = $1`, bench.busyReader, bench.now.Add(-time.Hour))
		bench.mustAsk(desk, daily, nil, bench.address("reader"))
		bench.mustAsk(desk, daily, nil, bench.address("reader"))
		bench.id(`INSERT INTO actions (type, state, requester_kind, requester_handle, target_session_id, depth)
			VALUES ($1, 'requested', 'operator', 'alice', $2, 1) RETURNING id`, domain.ActionTypeSessionTerminate, bench.busyReader)
		pgExec(t, bench.ctx, bench.pool, `UPDATE request_statuses SET done_at = $2, result = 'done' WHERE session_id = $1`, bench.busyReader, bench.now)
		if _, chosen := bench.mustAsk(desk, daily, nil, bench.address("reader")); chosen != bench.freeReader {
			t.Errorf("request to seat went to stopping elder %d, want non-stopping younger %d", chosen, bench.freeReader)
		}
	})
}
