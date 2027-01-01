package postgres_test

import (
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (bench *structureBench) launches() *postgres.OrchestrationRepo {
	return postgres.NewOrchestrationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, pgRing(bench.t, "v1", "a1", ""))
}

func (bench *structureBench) sessionRepo() *postgres.SessionRepo {
	return postgres.NewSessionRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, pgRing(bench.t, "v1", "a1", ""))
}

func (bench *structureBench) crewOf(atMost int) int64 {
	bench.t.Helper()
	plan := supportPlan("")
	plan.Seats[0].HeldBy = domain.PlanCount{AtMost: atMost}
	crew, err := bench.crews.CreateCrew(bench.ctx, bench.user, domain.Crew{
		StructureID: bench.create(plan, nil), Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		bench.t.Fatalf("create a crew of %d: %v", atMost, err)
	}
	return crew
}

func (bench *structureBench) seat(crew, session int64) int64 {
	bench.t.Helper()
	hold, err := bench.crews.HoldSeat(bench.ctx, bench.user, crew, "desk", session, domain.SeatPlacement{ByOwner: true}, bench.now)
	if err != nil {
		bench.t.Fatalf("seat session %d: %v", session, err)
	}
	return hold
}

func (bench *structureBench) ended(crew, hold int64, want domain.SeatHoldEnd) {
	bench.t.Helper()
	holds, err := bench.crews.ListSeatHolds(bench.ctx, bench.user, crew)
	if err != nil {
		bench.t.Fatalf("list the holds of crew %d: %v", crew, err)
	}
	for _, listed := range holds {
		if listed.ID == hold {
			if listed.End != want || (listed.EndedAt == nil) != (want == "") {
				bench.t.Errorf("hold %d ended with %q at %v, want %q", hold, listed.End, listed.EndedAt, want)
			}
			return
		}
	}
	bench.t.Errorf("hold %d is gone", hold)
}

func (bench *structureBench) close(session int64, reason apiv3.SessionEndReason) {
	bench.t.Helper()
	if _, err := bench.sessionRepo().CloseSession(bench.ctx, session, reason, bench.now); err != nil {
		bench.t.Fatalf("close session %d: %v", session, err)
	}
}

func (bench *structureBench) pending(session int64, state string) int64 {
	bench.t.Helper()
	return bench.id(`INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, handoff_note, requested_at, due_at)
		VALUES ($1, $2, $3::text, 'human', 'alice', $4, 'note', $5::timestamptz, CASE WHEN $3::text <> 'hibernated' THEN $5::timestamptz + interval '1 hour' END) RETURNING id`,
		session, bench.claude, state, bench.user, bench.now)
}

func TestEveryEndFreesTheSeatPG(t *testing.T) {
	later := func(bench *structureBench) time.Time { return bench.now.Add(time.Minute) }
	for _, tc := range []struct {
		name string
		end  func(bench *structureBench, session int64) error
		want domain.SeatHoldEnd
	}{
		{"stopped", func(bench *structureBench, session int64) error {
			bench.close(session, apiv3.SessionEndStopRequested)
			return nil
		}, domain.SeatHoldStopped},
		{"ended by itself", func(bench *structureBench, session int64) error {
			bench.close(session, apiv3.SessionEndSessionLeft)
			return nil
		}, domain.SeatHoldEndedByItself},
		{"no sign of life", func(bench *structureBench, _ int64) error {
			_, err := postgres.NewWorkerRepo(bench.pool).ExpireIdleSessions(bench.ctx, later(bench), nil, later(bench))
			return err
		}, domain.SeatHoldExpired},
		{"machine enrolled again", func(bench *structureBench, _ int64) error {
			_, err := postgres.NewMachineRepo(bench.pool).EndMachineSessions(bench.ctx, bench.machine, apiv3.SessionEndTokenRevoked, bench.now)
			return err
		}, domain.SeatHoldMachineRevoked},
		{"machine revoked", func(bench *structureBench, _ int64) error {
			_, err := postgres.NewUIRepo(bench.pool).RevokeMachine(bench.ctx, bench.machine, bench.now, "alice", "lost")
			return err
		}, domain.SeatHoldMachineRevoked},
		{"asleep", func(bench *structureBench, session int64) error {
			bench.pending(session, domain.HandoffStateHibernated)
			bench.close(session, apiv3.SessionEndHibernated)
			return nil
		}, ""},
		{"asleep, machine revoked", func(bench *structureBench, session int64) error {
			bench.pending(session, domain.HandoffStateHibernated)
			bench.close(session, apiv3.SessionEndHibernated)
			_, err := postgres.NewUIRepo(bench.pool).RevokeMachine(bench.ctx, bench.machine, later(bench), "alice", "lost")
			return err
		}, domain.SeatHoldMachineRevoked},
		{"asleep, machine enrolled again", func(bench *structureBench, session int64) error {
			bench.pending(session, domain.HandoffStateHibernated)
			bench.close(session, apiv3.SessionEndHibernated)
			_, err := postgres.NewMachineRepo(bench.pool).EndMachineSessions(bench.ctx, bench.machine, apiv3.SessionEndTokenRevoked, later(bench))
			return err
		}, domain.SeatHoldMachineRevoked},
		{"successor on its way, machine revoked", func(bench *structureBench, session int64) error {
			bench.pending(session, domain.HandoffStateLaunch)
			bench.close(session, apiv3.SessionEndHandoff)
			_, err := postgres.NewUIRepo(bench.pool).RevokeMachine(bench.ctx, bench.machine, later(bench), "alice", "lost")
			return err
		}, ""},
		{"ended and abandoned at the same moment", func(bench *structureBench, session int64) error {
			handoff := bench.pending(session, domain.HandoffStateLaunch)
			bench.close(session, apiv3.SessionEndHandoff)
			worker := postgres.NewWorkerRepo(bench.pool)
			if freed, err := worker.FreeUnclaimedSeats(bench.ctx, later(bench), later(bench)); err != nil || freed != 0 {
				bench.t.Errorf("places freed while the successor is on its way: %d, %v", freed, err)
			}
			pgExec(bench.t, bench.ctx, bench.pool, `UPDATE handoffs SET state = 'abandoned', abandoned_at = $2, due_at = NULL WHERE id = $1`, handoff, later(bench))
			freed, err := worker.FreeUnclaimedSeats(bench.ctx, later(bench), later(bench))
			if freed != 1 {
				bench.t.Errorf("places freed by the sweep: %d, want 1", freed)
			}
			return err
		}, domain.SeatHoldHandoffAbandoned},
		{"ended while asleep", func(bench *structureBench, session int64) error {
			bench.pending(session, domain.HandoffStateHibernated)
			bench.close(session, apiv3.SessionEndHibernated)
			_, err := bench.launches().AbandonHibernatedHandoff(bench.ctx, session, domain.HandoffAbandonSleepCancelled, "", later(bench))
			return err
		}, domain.SeatHoldStopped},
		{"successor on its way", func(bench *structureBench, session int64) error {
			bench.pending(session, domain.HandoffStateLaunch)
			bench.close(session, apiv3.SessionEndHandoff)
			return nil
		}, ""},
		{"handoff abandoned after the end", func(bench *structureBench, session int64) error {
			handoff := bench.pending(session, domain.HandoffStateLaunch)
			bench.close(session, apiv3.SessionEndHandoff)
			_, err := bench.launches().AbandonHandoff(bench.ctx, handoff, domain.HandoffAbandonLaunchFailed, "refused", later(bench))
			return err
		}, domain.SeatHoldHandoffAbandoned},
		{"handoff abandoned by the worker", func(bench *structureBench, session int64) error {
			handoff := bench.pending(session, domain.HandoffStateLaunch)
			bench.close(session, apiv3.SessionEndHandoff)
			_, err := postgres.NewWorkerRepo(bench.pool).AbandonHandoff(bench.ctx, handoff, domain.HandoffAbandonSuccessorNotDeclared, "late", later(bench))
			return err
		}, domain.SeatHoldHandoffAbandoned},
		{"handoff abandoned, session alive", func(bench *structureBench, session int64) error {
			handoff := bench.pending(session, domain.HandoffStateLaunch)
			_, err := bench.launches().AbandonHandoff(bench.ctx, handoff, domain.HandoffAbandonLaunchFailed, "refused", later(bench))
			return err
		}, ""},
		{"note cancelled after a silent end", func(bench *structureBench, session int64) error {
			handoff := bench.pending(session, domain.HandoffStateNote)
			worker := postgres.NewWorkerRepo(bench.pool)
			if _, err := worker.ExpireIdleSessions(bench.ctx, later(bench), nil, later(bench)); err != nil {
				return err
			}
			_, err := worker.SilentlyCancelHandoff(bench.ctx, handoff, domain.HandoffAbandonSessionEnded, "session ended", later(bench).Add(time.Minute))
			return err
		}, domain.SeatHoldExpired},
		{"note cancelled by the end", func(bench *structureBench, session int64) error {
			bench.pending(session, domain.HandoffStateNote)
			bench.close(session, apiv3.SessionEndStopRequested)
			return nil
		}, domain.SeatHoldStopped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
			crew, session := bench.crewOf(1), bench.declare("aaaaa")
			hold := bench.seat(crew, session)
			if err := tc.end(bench, session); err != nil {
				t.Fatalf("end: %v", err)
			}
			bench.ended(crew, hold, tc.want)
		})
	}
}

func TestPredecessorEndKeepsTheSeatOfItsSuccessorPG(t *testing.T) {
	_, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, first, heir := bench.crewOf(1), bench.declare("aaaaa"), bench.declare("bbbbb")
	hold := bench.seat(crew, first)
	bench.handOver(first, heir)
	bench.close(first, apiv3.SessionEndHandoff)
	bench.ended(crew, hold, "")
	bench.open(crew, heir)
	bench.close(heir, apiv3.SessionEndStopRequested)
	bench.ended(crew, hold, domain.SeatHoldStopped)
}

func TestResumedSessionReturnsToItsSeatPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.crewOf(1)
	resume := func(closed int64, code string) int64 {
		t.Helper()
		session := bench.declare(code)
		if err := bench.sessionRepo().LinkResumedSession(ctx, closed, session, bench.now); err != nil {
			t.Fatalf("resume session %d: %v", closed, err)
		}
		return session
	}
	first := bench.declare("aaaaa")
	bench.seat(crew, first)
	bench.close(first, apiv3.SessionEndSessionLeft)
	back := resume(first, "bbbbb")
	bench.open(crew, back)

	bench.close(back, apiv3.SessionEndStopRequested)
	other := bench.declare("ccccc")
	taken := bench.seat(crew, other)
	homeless := resume(back, "ddddd")
	bench.open(crew, other)

	if err := bench.crews.EndSeatHold(ctx, bench.user, taken, domain.SeatHoldFreedByOwner, bench.now); err != nil {
		t.Fatalf("free the seat: %v", err)
	}
	bench.close(other, apiv3.SessionEndSessionLeft)
	resume(other, "eeeee")
	bench.open(crew)
	bench.close(homeless, apiv3.SessionEndSessionLeft)
	bench.open(crew, resume(homeless, "fffff"))
}

func TestLateSessionNeverTakesAGivenSeatPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, launcher := bench.crewOf(1), bench.declare("aaaaa")
	action := bench.launch(launcher)
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, crew, "desk", action, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if failed, err := postgres.NewWorkerRepo(bench.pool).FailOrphanAction(ctx, action, domain.ActionStateRequested, []byte(`{}`), bench.now); err != nil || !failed {
		t.Fatalf("expire the launch: %v, %v", failed, err)
	}
	other, late := bench.declare("bbbbb"), bench.declare("ccccc")
	bench.seat(crew, other)
	for _, lost := range []bool{true, false} {
		arrival, err := bench.launches().SeatLaunchedSession(ctx, action, late, bench.now)
		if err != nil || arrival.Lost != lost || (lost && arrival.SeatName != "Front desk") {
			t.Errorf("late arrival = %+v, %v, want lost %v: it is said once", arrival, err, lost)
		}
	}
	bench.open(crew, other)

	heir := bench.declare("ddddd")
	bench.close(other, apiv3.SessionEndStopRequested)
	bench.handOver(late, heir)
	bench.open(crew)

	successor := bench.declare("eeeee")
	bench.handOver(launcher, successor)
	if err := bench.launches().SignalCurrentRelay(ctx, launcher, "It holds no seat.", bench.now); err != nil {
		t.Fatalf("signal the launcher: %v", err)
	}
	var line string
	if err := bench.pool.QueryRow(ctx, `SELECT line FROM breadcrumbs WHERE to_session = $1`, successor).Scan(&line); err != nil || strings.Contains(line, "seat") {
		t.Errorf("signal of the current relay = %q, %v, want it sealed", line, err)
	}
}

func TestRetriedLaunchKeepsItsPlacePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, launcher := bench.crewOf(1), bench.declare("aaaaa")
	first, second := bench.launch(launcher), bench.launch(launcher)
	reserved, err := bench.crews.ReserveSeat(ctx, bench.user, crew, "desk", first, domain.SeatPlacement{ByOwner: true}, bench.now)
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if failed, err := bench.launches().FailSpawnAction(ctx, first, []byte(`{}`), bench.now); err != nil || !failed {
		t.Fatalf("fail the first launch: %v, %v", failed, err)
	}
	if err := bench.launches().RepeatSeatReservation(ctx, first, second, bench.now); err != nil {
		t.Fatalf("keep the place: %v", err)
	}
	bench.ended(crew, reserved, domain.SeatHoldLaunchFailed)
	arrived := bench.declare("bbbbb")
	if arrival, err := bench.launches().SeatLaunchedSession(ctx, second, arrived, bench.now); err != nil || arrival.Lost {
		t.Fatalf("the second launch arrives: %+v, %v", arrival, err)
	}
	bench.open(crew, arrived)

	third := bench.launch(launcher)
	if err := bench.launches().RepeatSeatReservation(ctx, bench.launch(bench.declare("zzzzz")), third, bench.now); err != nil {
		t.Fatalf("retry a launch without a seat: %v", err)
	}
	if counts, err := bench.count(bench.user, crew); err != nil || counts["desk"] != 1 {
		t.Errorf("places after the retries = %v, %v", counts, err)
	}
}
