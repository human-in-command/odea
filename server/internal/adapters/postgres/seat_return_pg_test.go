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

func TestReturningSessionRespectsSessionsUnderPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	plan := supportPlan("")
	plan.Seats[0].Above = "lead"
	plan.Seats[0].HeldBy = domain.PlanCount{AtMost: 2}
	underLead := 1
	lead := plan.Seats[0]
	lead.Key, lead.Name, lead.Above, lead.HeldBy, lead.SessionsUnder = "lead", "Lead", "", domain.PlanCount{AtMost: 1}, &underLead
	plan.Seats = append(plan.Seats, lead)
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: bench.create(plan, nil), Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create crew: %v", err)
	}
	leadSess, first, second := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")
	bench.hold(crew, "lead", leadSess)
	bench.hold(crew, "desk", first)
	bench.close(first, apiv3.SessionEndSessionLeft)

	helperAct, _ := bench.launchInto(leadSess, "")
	helper := bench.arrive(helperAct, "ddddd")
	blocked := bench.resume(first, "eeeee", bench.now.Add(time.Minute))
	bench.open(crew, leadSess, helper)
	bench.told(blocked, 1)

	bench.close(helper, apiv3.SessionEndSessionLeft)
	bench.hold(crew, "desk", second)
	bench.resume(helper, "fffff", bench.now.Add(2*time.Minute))
	bench.open(crew, leadSess, second)
}

func TestReturningSessionRespectsBlockModeLevelsPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	for rank, model := range map[int]string{
		domain.BasicRank:    "test-basic",
		domain.StandardRank: "test-std",
		domain.MaxRank:      "test-max",
	} {
		pgExec(t, ctx, bench.pool, `INSERT INTO user_level_model_choices (owner_user_id, tool, provider, level_rank, model_id) VALUES ($1, 'claude-code', '', $2, $3)`, bench.user, rank, model)
	}
	plan := supportPlan("")
	plan.Seats[0].HeldBy = domain.PlanCount{AtMost: 2}
	plan.Seats[0].Levels = domain.SeatLevels{Lowest: domain.CognitiveLevelStandard, Highest: domain.CognitiveLevelExpert}
	crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: bench.create(plan, nil), Version: 1, Name: "Strict", Mode: domain.CrewBlocks, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create crew: %v", err)
	}
	resumeWith := func(closed int64, code, model string, at time.Time) int64 {
		t.Helper()
		session := bench.declare(code)
		pgExec(t, ctx, bench.pool, `UPDATE sessions SET started_at = $2, model = $3 WHERE id = $1`, session, at, model)
		if err := bench.sessionRepo().LinkResumedSession(ctx, closed, session, at); err != nil {
			t.Fatalf("resume %d with %s: %v", closed, model, err)
		}
		return session
	}
	for _, tc := range []struct {
		name  string
		codes [2]string
		model string
		admit bool
	}{
		{"below lowest", [2]string{"a0001", "a0002"}, "test-basic", false},
		{"unknown model", [2]string{"b0001", "b0002"}, "unranked-model", false},
		{"above highest", [2]string{"c0001", "c0002"}, "test-max", false},
		{"within range", [2]string{"d0001", "d0002"}, "test-std", true},
	} {
		initial := bench.declare(tc.codes[0])
		bench.hold(crew, "desk", initial)
		bench.close(initial, apiv3.SessionEndSessionLeft)
		returned := resumeWith(initial, tc.codes[1], tc.model, bench.now.Add(time.Minute))
		if tc.admit {
			bench.open(crew, returned)
			bench.told(returned, 0)
			bench.close(returned, apiv3.SessionEndSessionLeft)
		} else {
			bench.open(crew)
			bench.told(returned, 1)
		}
	}

	sleeper := bench.declare("e0001")
	bench.hold(crew, "desk", sleeper)
	handoff := bench.pending(sleeper, domain.HandoffStateHibernated)
	bench.close(sleeper, apiv3.SessionEndHibernated)
	if _, err := postgres.NewUIRepo(bench.pool).RevokeMachine(ctx, bench.machine, bench.now, "alice", "lost"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	woken := bench.declare("e0002")
	pgExec(t, ctx, bench.pool, `UPDATE sessions SET model = 'test-basic' WHERE id = $1`, woken)
	pgExec(t, ctx, bench.pool, `UPDATE handoffs SET state = 'launch', due_at = $2 WHERE id = $1`, handoff, bench.now.Add(time.Hour))
	bench.attach(handoff, sleeper, woken)
	bench.open(crew)
	bench.told(woken, 1)
}
