package postgres_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
	"odea/shared/apiv3"
)

type sharedSeatBench struct {
	*structureBench
	crew, thread   int64
	elder, younger int64
	elderHold      int64
	human          int64
}

func newSharedSeatBench(t *testing.T, isWokenByAll bool) *sharedSeatBench {
	t.Helper()
	_, seats := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	bench := &sharedSeatBench{structureBench: seats}
	bench.crew = bench.install(presentPlan(domain.PlanParticipant{
		Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent, WokenByAll: isWokenByAll,
	}), nil)
	bench.thread = bench.daily(bench.crew)
	bench.elder, bench.younger = bench.declare("aaaaa"), bench.declare("bbbbb")
	pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET started_at = $2 WHERE id = $1`, bench.elder, bench.now.Add(-time.Hour))
	bench.hold(bench.crew, "desk", bench.younger)
	bench.elderHold = bench.hold(bench.crew, "desk", bench.elder)
	bench.human = bench.id(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'alice', '', $2) RETURNING id`, bench.machine, bench.user)
	entries := bench.id(`SELECT max(id) FROM messages`)
	bench.receive(bench.elder, entries)
	bench.receive(bench.younger, entries)
	return bench
}

func (bench *sharedSeatBench) write(author int64, session, replyTo *int64) int64 {
	return bench.writeAt(author, session, replyTo, bench.now.Add(time.Minute))
}

func (bench *sharedSeatBench) writeAt(author int64, session, replyTo *int64, at time.Time) int64 {
	bench.t.Helper()
	return bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, reply_to, created_at)
		VALUES ($1, $2, 'message', $3, $4, 'hello', $5, $6) RETURNING id`, bench.thread, bench.user, author, session, replyTo, at)
}

func (bench *sharedSeatBench) asks(session int64) int64 {
	bench.t.Helper()
	message := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
		VALUES ($1, $2, 'request', $3, 'please', $4) RETURNING id`, bench.thread, bench.user, bench.gemini, bench.now.Add(time.Minute))
	bench.id(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3) RETURNING id`, message, bench.claude, session)
	return message
}

func (bench *sharedSeatBench) rings() int64 {
	bench.t.Helper()
	return bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, content, event, event_data, created_at)
		VALUES ($1, $2, 'system', 'line', 'wake', '{"what":"occurrence","number":1}', $3) RETURNING id`, bench.thread, bench.user, bench.now.Add(time.Minute))
}

func (bench *sharedSeatBench) wakes(moment string, session, message int64, want bool) {
	bench.t.Helper()
	state, err := bench.launches().GetDeliverySessionState(bench.ctx, session)
	if err != nil {
		bench.t.Fatalf("%s: read the session: %v", moment, err)
	}
	items, err := bench.launches().FetchUndeliveredItems(bench.ctx, state, state.InboxMsgCursor, state.InboxBCCursor, 50)
	if err != nil {
		bench.t.Fatalf("%s: fetch: %v", moment, err)
	}
	got := slices.ContainsFunc(items, func(item domain.DeliveryItem) bool { return item.MessageID == message })
	if got != want {
		bench.t.Errorf("%s: session %d is woken = %v, want %v", moment, session, got, want)
	}
}

func (bench *sharedSeatBench) receive(session, upto int64) {
	bench.t.Helper()
	if _, _, err := bench.launches().AdvanceDeliveryCursor(bench.ctx, session, upto, 0, domain.WakeModePush, bench.now); err != nil {
		bench.t.Fatalf("session %d receives: %v", session, err)
	}
}

func (bench *sharedSeatBench) attachAt(handoff, pred, succ int64, when time.Time) {
	bench.t.Helper()
	_, takeover, err := domain.EncodeEventFields(domain.InvitedEvent{Cause: domain.InviteCauseHandoff, Handoff: &domain.HandoffDetail{
		HandoffID: handoff, Predecessor: "agent@host#aaaaa", PredecessorSessionID: pred, Successor: "agent@host#ccccc", SuccessorSessionID: succ,
	}})
	if err != nil {
		bench.t.Fatalf("encode the takeover line: %v", err)
	}
	handoffs := bench.launches()
	if err := postgres.NewTxManager(bench.pool).WithinTx(bench.ctx, func(txCtx context.Context) error {
		done, _, err := handoffs.CompleteHandoffAttachment(txCtx, handoff, pred, bench.claude, succ, "relay", takeover, when)
		if err == nil && !done {
			err = errors.New("the handoff did not complete")
		}
		return err
	}); err != nil {
		bench.t.Fatalf("hand %d over to %d: %v", pred, succ, err)
	}
}

func TestAMessageWakesOneSessionOfTheSeatPG(t *testing.T) {
	for name, tried := range map[string]struct {
		isWokenByAll           bool
		write                  func(*sharedSeatBench) int64
		wantElder, wantYounger bool
	}{
		"a message to nobody": {true, func(bench *sharedSeatBench) int64 { return bench.write(bench.gemini, nil, nil) }, true, false},
		"a message to nobody, in a seat left asleep": {false, func(bench *sharedSeatBench) int64 {
			return bench.write(bench.gemini, nil, nil)
		}, false, false},
		"the owner":                          {true, func(bench *sharedSeatBench) int64 { return bench.write(bench.human, nil, nil) }, true, false},
		"the owner, in a seat left asleep":   {false, func(bench *sharedSeatBench) int64 { return bench.write(bench.human, nil, nil) }, true, false},
		"a wake-up":                          {true, (*sharedSeatBench).rings, true, false},
		"a wake-up, in a seat left asleep":   {false, (*sharedSeatBench).rings, true, false},
		"a request to the younger":           {true, func(bench *sharedSeatBench) int64 { return bench.asks(bench.younger) }, false, true},
		"a request to the elder":             {true, func(bench *sharedSeatBench) int64 { return bench.asks(bench.elder) }, true, false},
		"a message of the younger to nobody": {true, func(bench *sharedSeatBench) int64 { return bench.write(bench.claude, &bench.younger, nil) }, true, false},
		"a message of the elder to nobody":   {true, func(bench *sharedSeatBench) int64 { return bench.write(bench.claude, &bench.elder, nil) }, false, false},
		"an answer to the younger": {true, func(bench *sharedSeatBench) int64 {
			theirs := bench.write(bench.claude, &bench.younger, nil)
			bench.receive(bench.elder, theirs)
			return bench.write(bench.gemini, nil, &theirs)
		}, false, true},
		"the owner answers the younger, in a seat left asleep": {false, func(bench *sharedSeatBench) int64 {
			theirs := bench.write(bench.claude, &bench.younger, nil)
			return bench.write(bench.human, nil, &theirs)
		}, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			bench := newSharedSeatBench(t, tried.isWokenByAll)
			message := tried.write(bench)
			bench.wakes(name, bench.elder, message, tried.wantElder)
			bench.wakes(name, bench.younger, message, tried.wantYounger)
		})
	}
}

func TestWhatOneSessionDidNotWakeForIsReadLaterPG(t *testing.T) {
	bench := newSharedSeatBench(t, true)
	held := bench.write(bench.gemini, nil, nil)
	bench.wakes("before its request", bench.younger, held, false)
	asked := bench.asks(bench.younger)
	bench.wakes("with its request", bench.younger, held, true)
	bench.receive(bench.younger, asked)
	bench.wakes("read by the younger first", bench.elder, held, true)
}

func TestTheSeatKeepsOneSessionToWakePG(t *testing.T) {
	t.Run("the elder is stopping", func(t *testing.T) {
		bench := newSharedSeatBench(t, true)
		read := bench.write(bench.gemini, nil, nil)
		bench.receive(bench.elder, read)
		bench.id(`INSERT INTO actions (type, state, requester_kind, requester_handle, target_session_id, depth)
			VALUES ($1, 'requested', 'operator', 'alice', $2, 1) RETURNING id`, domain.ActionTypeSessionTerminate, bench.elder)
		bench.wakes("what the elder already has", bench.younger, read, false)
		message := bench.write(bench.gemini, nil, nil)
		bench.wakes("the one being stopped", bench.elder, message, false)
		bench.wakes("its colleague", bench.younger, message, true)
	})
	t.Run("the elder seat is stopping", func(t *testing.T) {
		bench := newSharedSeatBench(t, true)
		pgExec(t, bench.ctx, bench.pool, `UPDATE seat_holds SET stops_since = $2 WHERE id = $1`, bench.elderHold, bench.now)
		message := bench.write(bench.gemini, nil, nil)
		bench.wakes("the seat leaving the plan", bench.elder, message, false)
		bench.wakes("its colleague", bench.younger, message, true)
		bench.receive(bench.younger, message)
		if _, err := bench.messaging().LeaveThread(bench.ctx, bench.agent(bench.younger), bench.thread, "done", true); err != nil {
			t.Fatalf("leave: %v", err)
		}
		pgExec(t, bench.ctx, bench.pool, `UPDATE messages SET silent = TRUE WHERE kind = 'system'`)
		bench.wakes("the stopping seat after colleague left", bench.elder, message, false)
	})
	t.Run("the elder is hibernated", func(t *testing.T) {
		bench := newSharedSeatBench(t, true)
		read := bench.write(bench.gemini, nil, nil)
		bench.receive(bench.elder, read)
		handoff := bench.pending(bench.elder, string(domain.HandoffStateHibernated))
		pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET ended_at = $2, end_reason = 'hibernated' WHERE id = $1`, bench.elder, bench.now.Add(2*time.Minute))
		bench.wakes("what the elder already had", bench.younger, read, false)
		message := bench.writeAt(bench.gemini, nil, nil, bench.now.Add(3*time.Minute))
		bench.wakes("the awake younger", bench.younger, message, true)
		if got, err := bench.launches().ReadSleepingParticipation(bench.ctx, bench.thread, handoff); err != nil || got != domain.SleepingParticipationQuiet {
			t.Errorf("hibernated elder participation = %q, %v, want %q", got, err, domain.SleepingParticipationQuiet)
		}
	})
	t.Run("the hibernated elder returns after the younger took it", func(t *testing.T) {
		bench := newSharedSeatBench(t, true)
		handoff := bench.pending(bench.elder, string(domain.HandoffStateHibernated))
		pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET ended_at = $2, end_reason = 'hibernated' WHERE id = $1`, bench.elder, bench.now.Add(2*time.Minute))
		taken := bench.writeAt(bench.gemini, nil, nil, bench.now.Add(3*time.Minute))
		bench.wakes("younger while elder hibernates", bench.younger, taken, true)
		bench.receive(bench.younger, taken)
		heir := bench.declare("ccccc")
		returnedAt := bench.now.Add(4 * time.Minute)
		pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET started_at = $2 WHERE id = $1`, heir, returnedAt)
		pgExec(t, bench.ctx, bench.pool, `UPDATE handoffs SET state = 'launch', due_at = $2 WHERE id = $1`, handoff, bench.now.Add(time.Hour))
		bench.attachAt(handoff, bench.elder, heir, returnedAt)
		bench.wakes("returning heir skips what younger took", heir, taken, false)
		fresh := bench.writeAt(bench.gemini, nil, nil, bench.now.Add(5*time.Minute))
		bench.wakes("returning heir takes the next message", heir, fresh, true)
		bench.wakes("younger leaves the next message to heir", bench.younger, fresh, false)
	})
	t.Run("the relayed elder returns after the younger took it", func(t *testing.T) {
		bench := newSharedSeatBench(t, true)
		handoff := bench.pending(bench.elder, string(domain.HandoffStateLaunch))
		pgExec(t, bench.ctx, bench.pool, `UPDATE handoffs SET deposited_at = $2 WHERE id = $1`, handoff, bench.now.Add(2*time.Minute))
		taken := bench.writeAt(bench.gemini, nil, nil, bench.now.Add(3*time.Minute))
		bench.wakes("elder in launch stays quiet", bench.elder, taken, false)
		bench.wakes("younger while elder relays", bench.younger, taken, true)
		bench.receive(bench.younger, taken)
		heir := bench.declare("ccccc")
		returnedAt := bench.now.Add(4 * time.Minute)
		pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET started_at = $2 WHERE id = $1`, heir, returnedAt)
		bench.attachAt(handoff, bench.elder, heir, returnedAt)
		bench.wakes("relay heir skips what younger took", heir, taken, false)
		fresh := bench.writeAt(bench.gemini, nil, nil, bench.now.Add(5*time.Minute))
		bench.wakes("relay heir takes the next message", heir, fresh, true)
		bench.wakes("younger leaves the next message to relay heir", bench.younger, fresh, false)
	})
	t.Run("the elder ended", func(t *testing.T) {
		bench := newSharedSeatBench(t, true)
		read := bench.write(bench.gemini, nil, nil)
		bench.receive(bench.elder, read)
		if _, err := bench.sessionRepo().CloseSession(bench.ctx, bench.elder, apiv3.SessionEndStopRequested, bench.now.Add(2*time.Minute)); err != nil {
			t.Fatalf("close session %d: %v", bench.elder, err)
		}
		pgExec(t, bench.ctx, bench.pool, `UPDATE messages SET silent = TRUE WHERE kind = 'system'`)
		pgExec(t, bench.ctx, bench.pool, `DELETE FROM breadcrumbs WHERE to_session = $1`, bench.younger)
		bench.wakes("what the elder already had", bench.younger, read, false)
		bench.wakes("a new message", bench.younger, bench.writeAt(bench.gemini, nil, nil, bench.now.Add(3*time.Minute)), true)
	})
	t.Run("the elder left the thread", func(t *testing.T) {
		bench := newSharedSeatBench(t, true)
		if _, err := bench.messaging().LeaveThread(bench.ctx, bench.agent(bench.elder), bench.thread, "done here", true); err != nil {
			t.Fatalf("leave: %v", err)
		}
		bench.wakes("the one who stays", bench.younger, bench.write(bench.gemini, nil, nil), true)
	})
	t.Run("the elder was relayed", func(t *testing.T) {
		bench := newSharedSeatBench(t, true)
		heir := bench.declare("ccccc")
		bench.handOver(bench.elder, heir)
		message := bench.write(bench.gemini, nil, nil)
		bench.wakes("the relay", heir, message, true)
		bench.wakes("its colleague", bench.younger, message, false)
	})
	t.Run("the elder reads from this very message", func(t *testing.T) {
		bench := newSharedSeatBench(t, true)
		first := bench.write(bench.gemini, nil, nil)
		pgExec(t, bench.ctx, bench.pool, `UPDATE thread_participants SET reads_from = $2 WHERE thread_id = $1 AND session_id IN ($3, $4)`,
			bench.thread, first, bench.elder, bench.younger)
		bench.wakes("the elder", bench.elder, first, true)
		bench.wakes("the younger", bench.younger, first, false)
	})
	t.Run("a seat wake-up prefers awake non-stopping younger and survives elder return", func(t *testing.T) {
		bench := newSharedSeatBench(t, true)
		youngerLineage := bench.id(`SELECT lineage_id FROM sessions WHERE id = $1`, bench.younger)
		handoff := bench.pending(bench.elder, string(domain.HandoffStateHibernated))
		pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET ended_at = $2, end_reason = 'hibernated' WHERE id = $1`, bench.elder, bench.now.Add(2*time.Minute))

		worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
		wantYounger := []workerports.WakeupRecipientTarget{{SessionID: bench.younger, LineageID: youngerLineage}}
		seatRec, err := worker.ResolveWakeupRecipients(bench.ctx, workerports.WakeupRow{
			ThreadID: bench.thread, TargetCrewID: &bench.crew, TargetSeats: []domain.SeatKey{"desk"},
		})
		if err != nil || !slices.Equal(seatRec.Targets, wantYounger) {
			t.Fatalf("seat wakeup while elder hibernates = %+v, %v, want %+v", seatRec, err, wantYounger)
		}
		allRec, err := worker.ResolveWakeupRecipients(bench.ctx, workerports.WakeupRow{ThreadID: bench.thread})
		if err != nil || !slices.Equal(allRec.Targets, wantYounger) {
			t.Fatalf("standing wakeup while elder hibernates = %+v, %v, want %+v", allRec, err, wantYounger)
		}

		ringEvent, ringData, err := domain.EncodeStoredWake(domain.WakeEvent{
			HasNumber: true, Number: 1, Seats: []domain.SeatKey{"desk"}, Text: "Check queue", What: domain.WakeWhatOccurrence,
		}, []int64{youngerLineage})
		if err != nil {
			t.Fatalf("encode stored wake: %v", err)
		}
		ringMsg := bench.id(`INSERT INTO messages (thread_id, owner_user_id, kind, content, event, event_data, created_at)
			VALUES ($1, $2, 'system', 'Wake-up #1: Check queue', $3, $4, $5) RETURNING id`,
			bench.thread, bench.user, ringEvent, ringData, bench.now.Add(3*time.Minute))

		heir := bench.declare("ccccc")
		returnedAt := bench.now.Add(4 * time.Minute)
		pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET started_at = $2 WHERE id = $1`, heir, returnedAt)
		pgExec(t, bench.ctx, bench.pool, `UPDATE handoffs SET state = 'launch', due_at = $2 WHERE id = $1`, handoff, bench.now.Add(time.Hour))
		bench.attachAt(handoff, bench.elder, heir, returnedAt)

		bench.wakes("chosen younger still wakes after elder returns", bench.younger, ringMsg, true)
		bench.wakes("returning heir stays quiet for younger's wake-up", heir, ringMsg, false)

		pgExec(t, bench.ctx, bench.pool, `UPDATE seat_holds SET stops_since = $2 WHERE id = $1`, bench.elderHold, bench.now.Add(5*time.Minute))
		stoppingRec, err := worker.ResolveWakeupRecipients(bench.ctx, workerports.WakeupRow{
			ThreadID: bench.thread, TargetCrewID: &bench.crew, TargetSeats: []domain.SeatKey{"desk"},
		})
		if err != nil || !slices.Equal(stoppingRec.Targets, wantYounger) {
			t.Fatalf("seat wakeup while elder seat stops = %+v, %v, want %+v", stoppingRec, err, wantYounger)
		}
	})
}

func TestAFormerHolderStayingInTheThreadDoesNotSilenceTheSeatPG(t *testing.T) {
	bench := newSharedSeatBench(t, true)
	newest := bench.declare("ccccc")
	pgExec(t, bench.ctx, bench.pool, `UPDATE sessions SET started_at = $2 WHERE id = $1`, newest, bench.now.Add(time.Second))
	bench.hold(bench.crew, "desk", newest)
	entries := bench.id(`SELECT max(id) FROM messages`)
	bench.receive(bench.elder, entries)
	bench.receive(bench.younger, entries)
	bench.receive(newest, entries)

	if err := bench.crews.EndSeatHold(bench.ctx, bench.user, bench.elderHold, domain.SeatHoldFreedByOwner, bench.now.Add(2*time.Minute)); err != nil {
		t.Fatalf("end seat hold: %v", err)
	}
	after := bench.now.Add(3 * time.Minute)
	written := bench.writeAt(bench.claude, &bench.elder, nil, after)
	bench.wakes("former holder writes: current elder", bench.younger, written, true)
	bench.wakes("former holder writes: current younger", newest, written, false)
	bench.receive(bench.younger, written)

	received := bench.writeAt(bench.gemini, nil, nil, after)
	bench.receive(bench.elder, received)
	bench.wakes("former holder receives: current elder", bench.younger, received, true)
	bench.wakes("former holder receives: current younger", newest, received, false)
	bench.receive(bench.younger, received)

	replied := bench.writeAt(bench.gemini, nil, &written, after)
	bench.receive(bench.elder, replied)
	bench.wakes("answer to former holder: current elder", bench.younger, replied, true)
	bench.wakes("answer to former holder: current younger", newest, replied, false)
}

func TestASleepingSessionWakesOnlyInItsTurnPG(t *testing.T) {
	bench := newSharedSeatBench(t, true)
	sleeping := func(moment string, handoff int64, want domain.SleepingParticipation) {
		t.Helper()
		if got, err := bench.launches().ReadSleepingParticipation(bench.ctx, bench.thread, handoff); err != nil || got != want {
			t.Errorf("%s: %q, %v, want %q", moment, got, err, want)
		}
	}
	elder, younger := bench.pending(bench.elder, string(domain.HandoffStateHibernated)), bench.pending(bench.younger, string(domain.HandoffStateHibernated))
	bench.write(bench.gemini, nil, nil)
	sleeping("the elder", elder, domain.SleepingParticipationOrdinary)
	sleeping("the younger", younger, domain.SleepingParticipationQuiet)
	bench.asks(bench.younger)
	sleeping("the younger, asked", younger, domain.SleepingParticipationOrdinary)
}
