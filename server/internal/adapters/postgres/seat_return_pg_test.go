package postgres_test

import (
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (bench *structureBench) told(session int64, want int) {
	bench.t.Helper()
	if got := bench.id(`SELECT count(*) FROM breadcrumbs WHERE to_session = $1`, session); got != int64(want) {
		bench.t.Errorf("session %d was told %d times, want %d", session, got, want)
	}
}

func (bench *structureBench) resume(closed int64, code string, startedAt time.Time) int64 {
	bench.t.Helper()
	session := bench.declare(code)
	pgExec(bench.t, bench.ctx, bench.pool, `UPDATE sessions SET started_at = $2 WHERE id = $1`, session, startedAt)
	if err := bench.sessionRepo().LinkResumedSession(bench.ctx, closed, session, startedAt); err != nil {
		bench.t.Fatalf("resume session %d: %v", closed, err)
	}
	return session
}

func (bench *structureBench) launchedBy(launcher int64) int64 {
	bench.t.Helper()
	return bench.id(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, requester_session_id, depth) VALUES ($1, $2, 'agent', 'web-claude@laptop', $2, 1) RETURNING id`, domain.ActionTypeSessionSpawn, launcher)
}

func TestSleeperOfARevokedMachineReturnsWhenThereIsRoomPG(t *testing.T) {
	for _, full := range []bool{false, true} {
		ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
		crew, sleeper := bench.crewOf(1), bench.declare("aaaaa")
		hold := bench.seat(crew, sleeper)
		handoff := bench.pending(sleeper, domain.HandoffStateHibernated)
		bench.close(sleeper, apiv3.SessionEndHibernated)
		if _, err := postgres.NewUIRepo(bench.pool).RevokeMachine(ctx, bench.machine, bench.now, "alice", "lost"); err != nil {
			t.Fatalf("revoke: %v", err)
		}
		bench.ended(crew, hold, domain.SeatHoldMachineRevoked)
		woken, other := bench.declare("bbbbb"), bench.declare("ccccc")
		if full {
			bench.seat(crew, other)
		}
		pgExec(t, ctx, bench.pool, `UPDATE handoffs SET state = 'launch', due_at = $2 WHERE id = $1`, handoff, bench.now.Add(time.Hour))
		bench.attach(handoff, sleeper, woken)
		if full {
			bench.open(crew, other)
			bench.told(woken, 1)
		} else {
			bench.open(crew, woken)
			bench.told(woken, 0)
		}
	}
}

func TestResumedSessionReturnsToTheLastPlaceItLeftPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, night := bench.crewOf(1), bench.crewOf(1)
	seated, heir := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.seat(crew, seated)
	merged := bench.seat(night, heir)
	bench.handOver(seated, heir)
	bench.ended(night, merged, domain.SeatHoldMerged)
	later := time.Now().Add(time.Hour)
	if _, err := bench.sessionRepo().CloseSession(ctx, heir, apiv3.SessionEndSessionLeft, later); err != nil {
		t.Fatalf("close the heir: %v", err)
	}
	bench.open(crew)
	back := bench.resume(heir, "ccccc", later.Add(time.Minute))
	bench.open(crew, back)
	bench.open(night)
}

func TestSessionBackWithoutItsPlaceIsToldOncePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, launcher := bench.crewOf(1), bench.declare("aaaaa")
	action := bench.launchedBy(launcher)
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, crew, "desk", action, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	first := bench.declare("bbbbb")
	if arrival, err := bench.launches().SeatLaunchedSession(ctx, action, first, bench.now); err != nil || arrival.Lost {
		t.Fatalf("arrive: %+v, %v", arrival, err)
	}
	bench.close(first, apiv3.SessionEndSessionLeft)
	other := bench.declare("ccccc")
	taken := bench.seat(crew, other)

	back := bench.resume(first, "ddddd", bench.now.Add(time.Minute))
	bench.told(back, 1)
	bench.told(launcher, 1)
	bench.close(back, apiv3.SessionEndSessionLeft)
	again := bench.resume(back, "eeeee", bench.now.Add(2*time.Minute))
	bench.told(again, 0)
	bench.told(launcher, 1)
	bench.open(crew, other)

	if err := bench.crews.EndSeatHold(ctx, bench.user, taken, domain.SeatHoldFreedByOwner, bench.now); err != nil {
		t.Fatalf("free the seat: %v", err)
	}
	bench.close(other, apiv3.SessionEndSessionLeft)
	bench.told(bench.resume(other, "fffff", bench.now.Add(time.Minute)), 0)
}

func TestLateSessionAlreadySeatedLosesNothingPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, elsewhere, launcher := bench.crewOf(1), bench.crewOf(1), bench.declare("aaaaa")
	action := bench.launchedBy(launcher)
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, crew, "desk", action, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if failed, err := bench.launches().FailSpawnAction(ctx, action, []byte(`{}`), bench.now); err != nil || !failed {
		t.Fatalf("expire the launch: %v, %v", failed, err)
	}
	late := bench.declare("bbbbb")
	bench.seat(elsewhere, late)
	if arrival, err := bench.launches().SeatLaunchedSession(ctx, action, late, bench.now); err != nil || arrival.Lost {
		t.Errorf("a seated session arrives late: %+v, %v", arrival, err)
	}
	bench.open(elsewhere, late)
	bench.open(crew)
}
