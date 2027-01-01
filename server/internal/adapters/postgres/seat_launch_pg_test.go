package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (bench *structureBench) team() int64 {
	bench.t.Helper()
	plan := supportPlan("")
	plan.Seats[0].Above = "lead"
	lead := plan.Seats[0]
	lead.Key, lead.Name, lead.Above = "lead", "Lead", ""
	plan.Seats = append(plan.Seats, lead)
	crew, err := bench.crews.CreateCrew(bench.ctx, bench.user, domain.Crew{
		StructureID: bench.create(plan, nil), Version: 1, Name: "Shop", Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		bench.t.Fatalf("create a crew with a lead: %v", err)
	}
	return crew
}

func (bench *structureBench) launchInto(launcher int64, seat domain.SeatKey) (int64, *domain.LaunchedSeat) {
	bench.t.Helper()
	action := bench.launch(launcher)
	hold, err := bench.launches().ReserveLaunchedSeat(bench.ctx, domain.SeatLaunch{
		ActionID: action, LauncherSessionID: launcher, Seat: seat, Level: domain.CognitiveLevelStandard,
	}, bench.now)
	if err != nil {
		bench.t.Fatalf("launch into %q: %v", seat, err)
	}
	return action, hold
}

func (bench *structureBench) arrive(action int64, code string) int64 {
	bench.t.Helper()
	session := bench.declare(code)
	if arrival, err := bench.launches().SeatLaunchedSession(bench.ctx, action, session, bench.now); err != nil || arrival.Lost {
		bench.t.Fatalf("%s arrives: %+v, %v", code, arrival, err)
	}
	return session
}

func TestLaunchedSessionHoldsTheNamedSeatPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, lead, heir := bench.team(), bench.declare("aaaaa"), bench.declare("bbbbb")
	if _, err := bench.crews.HoldSeat(ctx, bench.user, crew, "lead", lead, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Fatalf("seat the lead: %v", err)
	}
	bench.handOver(lead, heir)

	action, hold := bench.launchInto(heir, "desk")
	if hold == nil || hold.Seat != "desk" || hold.CountsFor != "" {
		t.Fatalf("the successor launches into the seat below: %+v", hold)
	}
	desk := bench.arrive(action, "ccccc")
	bench.open(crew, heir, desk)

	for name, launch := range map[string]struct {
		launcher int64
		seat     domain.SeatKey
		want     domain.SeatHold
	}{
		"a colleague":      {desk, "desk", domain.SeatHold{Seat: "desk"}},
		"the seat above":   {desk, "lead", domain.SeatHold{CountsFor: "desk"}},
		"no seat named":    {heir, "", domain.SeatHold{CountsFor: "lead"}},
		"outside the plan": {bench.declare("zzzzz"), "desk", domain.SeatHold{}},
	} {
		_, got := bench.launchInto(launch.launcher, launch.seat)
		if (got == nil) != (launch.want == domain.SeatHold{}) || (got != nil && (got.Seat != launch.want.Seat || got.CountsFor != launch.want.CountsFor || got.CrewID != crew)) {
			t.Errorf("%s: %+v, want %+v", name, got, launch.want)
		}
	}
}

func TestLaunchIntoASeatThatCannotTakeItIsRefusedPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, lead, outsider := bench.team(), bench.declare("aaaaa"), bench.declare("zzzzz")
	if _, err := bench.crews.HoldSeat(ctx, bench.user, crew, "lead", lead, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Fatalf("seat the lead: %v", err)
	}
	for name, tc := range map[string]struct {
		launch domain.SeatLaunch
		want   error
	}{
		"a seat out of the plan":    {domain.SeatLaunch{LauncherSessionID: lead, Seat: "nowhere", Level: domain.CognitiveLevelStandard}, domain.ErrSeatNotPlanned},
		"a level above the highest": {domain.SeatLaunch{LauncherSessionID: lead, Seat: "desk", Level: domain.CognitiveLevelMax}, nil},
		"a level not known":         {domain.SeatLaunch{LauncherSessionID: lead, Seat: "desk"}, nil},
		"the seat below":            {domain.SeatLaunch{LauncherSessionID: lead, Seat: "desk", Level: domain.CognitiveLevelStandard}, nil},
		"outside the structure":     {domain.SeatLaunch{LauncherSessionID: outsider, Seat: "nowhere"}, nil},
	} {
		if err := bench.launches().CheckLaunchedSeat(ctx, tc.launch); !errors.Is(err, tc.want) {
			t.Errorf("%s, checked: %v, want %v", name, err, tc.want)
		}
		if tc.want == nil {
			continue
		}
		tc.launch.ActionID = bench.launch(lead)
		if hold, err := bench.launches().ReserveLaunchedSeat(ctx, tc.launch, bench.now); hold != nil || !errors.Is(err, tc.want) {
			t.Errorf("%s, reserved: %+v, %v, want %v", name, hold, err, tc.want)
		}
	}
	bench.open(crew, lead)
}

func TestLevelOfALaunchIntoASeatPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, lead := bench.team(), bench.declare("aaaaa")
	if _, err := bench.crews.HoldSeat(ctx, bench.user, crew, "lead", lead, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Fatalf("seat the lead: %v", err)
	}
	for name, tc := range map[string]struct {
		seat  domain.SeatKey
		level domain.CognitiveLevel
		want  domain.LaunchedSeat
	}{
		"above the highest":             {"desk", domain.CognitiveLevelMax, domain.LaunchedSeat{SeatHold: domain.SeatHold{Seat: "desk"}}},
		"not known":                     {"desk", "", domain.LaunchedSeat{SeatHold: domain.SeatHold{CountsFor: "lead"}, LevelUnknown: true}},
		"not known, without a seat":     {"", "", domain.LaunchedSeat{SeatHold: domain.SeatHold{CountsFor: "lead"}}},
		"above the highest, a neighbor": {"lead", domain.CognitiveLevelMax, domain.LaunchedSeat{SeatHold: domain.SeatHold{Seat: "lead"}}},
	} {
		got, err := bench.launches().ReserveLaunchedSeat(ctx, domain.SeatLaunch{
			ActionID: bench.launch(lead), LauncherSessionID: lead, Seat: tc.seat, Level: tc.level,
		}, bench.now)
		if err != nil || got == nil || got.Seat != tc.want.Seat || got.CountsFor != tc.want.CountsFor || got.LevelUnknown != tc.want.LevelUnknown {
			t.Errorf("a level %s: %+v, %v, want %+v", name, got, err, tc.want)
		}
	}
}

func TestPlannedSeatOutlastsTheUnplannedOnePG(t *testing.T) {
	for name, unplannedFirst := range map[string]bool{"the predecessor holds the seat": false, "the successor holds the seat": true} {
		ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
		crew, lead := bench.team(), bench.declare("aaaaa")
		if _, err := bench.crews.HoldSeat(ctx, bench.user, crew, "lead", lead, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
			t.Fatalf("%s: seat the lead: %v", name, err)
		}
		planned, hold := bench.launchInto(lead, "desk")
		unplanned, kept := bench.launchInto(lead, "")
		seated, helper := bench.arrive(planned, "bbbbb"), bench.arrive(unplanned, "ccccc")
		pred, succ := seated, helper
		if unplannedFirst {
			pred, succ = helper, seated
		}
		bench.handOver(pred, succ)
		bench.ended(crew, hold.ID, "")
		bench.ended(crew, kept.ID, domain.SeatHoldMerged)
		bench.open(crew, lead, succ)
	}
}

func TestReliefArrivedTooLatePG(t *testing.T) {
	for name, tc := range map[string]struct {
		end  apiv3.SessionEndReason
		full bool
		free bool
		lost bool
		back bool
	}{
		"a wake-up, its place is taken":      {end: apiv3.SessionEndHibernated, full: true, lost: true},
		"a wake-up, its place is still free": {end: apiv3.SessionEndHibernated, back: true},
		"a handoff, its place is taken":      {end: apiv3.SessionEndHandoff, full: true, lost: true},
		"the owner had freed the place":      {end: apiv3.SessionEndHibernated, free: true},
	} {
		ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
		crew, former := bench.crewOf(1), bench.declare("aaaaa")
		hold := bench.seat(crew, former)
		action, handoff := bench.launch(former), bench.pending(former, domain.HandoffStateLaunch)
		pgExec(t, ctx, bench.pool, `UPDATE handoffs SET action_id = $2 WHERE id = $1`, handoff, action)
		bench.close(former, tc.end)
		if tc.free {
			if err := bench.crews.EndSeatHold(ctx, bench.user, hold, domain.SeatHoldFreedByOwner, bench.now); err != nil {
				t.Fatalf("%s: free the place: %v", name, err)
			}
		}
		if failed, err := bench.launches().FailSpawnAction(ctx, action, []byte(`{"expired":true}`), bench.now); err != nil || !failed {
			t.Fatalf("%s: expire the launch: %v, %v", name, failed, err)
		}
		later := bench.now.Add(time.Minute)
		if _, err := postgres.NewWorkerRepo(bench.pool).AbandonHandoff(ctx, handoff, domain.HandoffAbandonLaunchFailed, "expired", later); err != nil {
			t.Fatalf("%s: abandon the relief: %v", name, err)
		}
		bench.open(crew)
		other := bench.declare("bbbbb")
		if tc.full {
			bench.seat(crew, other)
		}
		late := bench.declare("ccccc")
		for _, lost := range []bool{tc.lost, false} {
			arrival, err := bench.launches().SeatLaunchedSession(ctx, action, late, later)
			if err != nil || arrival.Lost != lost || (lost && arrival.SeatName != "Front desk") {
				t.Errorf("%s: late arrival = %+v, %v, want lost %v: it is said once", name, arrival, err, lost)
			}
		}
		switch {
		case tc.full:
			bench.open(crew, other)
		case tc.back:
			bench.open(crew, late)
		default:
			bench.open(crew)
		}
	}
}

func TestUnplannedSessionFollowsItsLauncherPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, lead := bench.team(), bench.declare("aaaaa")
	if _, err := bench.crews.HoldSeat(ctx, bench.user, crew, "lead", lead, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Fatalf("seat the lead: %v", err)
	}
	failed, _ := bench.launchInto(lead, "")
	if done, err := bench.launches().FailSpawnAction(ctx, failed, []byte(`{}`), bench.now); err != nil || !done {
		t.Fatalf("fail the launch: %v, %v", done, err)
	}
	retry := bench.launch(lead)
	if err := bench.launches().RepeatSeatReservation(ctx, failed, retry, bench.now); err != nil {
		t.Fatalf("retry: %v", err)
	}
	helper := bench.arrive(retry, "bbbbb")
	bench.open(crew, lead, helper)
	if counts, err := bench.count(bench.user, crew); err != nil || len(counts) != 1 || counts["lead"] != 1 {
		t.Errorf("an unplanned session fills no seat: %v, %v", counts, err)
	}

	_, below := bench.launchInto(helper, "desk")
	if below == nil || below.Seat != "" || below.CountsFor != "lead" {
		t.Errorf("launched by an unplanned session: %+v, want it kept with the lead", below)
	}

	late, _ := bench.launchInto(lead, "")
	if done, err := bench.launches().FailSpawnAction(ctx, late, []byte(`{}`), bench.now); err != nil || !done {
		t.Fatalf("expire the launch: %v, %v", done, err)
	}
	latecomer := bench.arrive(late, "ccccc")
	bench.open(crew, lead, helper, latecomer)

	placed, err := bench.crews.HoldSeat(ctx, bench.user, crew, "desk", helper, domain.SeatPlacement{ByOwner: true}, bench.now)
	if err != nil {
		t.Fatalf("the owner seats an unplanned session: %v", err)
	}
	bench.close(latecomer, apiv3.SessionEndSessionLeft)
	bench.ended(crew, placed, "")
	bench.close(helper, apiv3.SessionEndStopRequested)
	bench.ended(crew, placed, domain.SeatHoldStopped)
	bench.open(crew, lead)
}

func TestLaunchedSeatsMigration000165(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000165_")); err != nil {
		t.Fatalf("migrate pre-000165: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'observe') RETURNING id`, structure)
	action := seed.id(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth) VALUES ('session_spawn', $1, 'human', 'alice', 1) RETURNING id`, seed.session(seed.claude, "", nil))
	kept := seed.id(`INSERT INTO seat_holds (crew_id, seat_key, action_id, started_at) VALUES ($1, 'desk', $2, $3) RETURNING id`, crew, action, seed.now)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000165: %v", err)
	}
	body, err := migrations.FS.ReadFile("000165_launched_seats.sql")
	if err != nil {
		t.Fatalf("read 000165: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	var seat string
	var countsFor *string
	if err := pool.QueryRow(ctx, `SELECT seat_key, counts_for_key FROM seat_holds WHERE id = $1`, kept).Scan(&seat, &countsFor); err != nil || seat != "desk" || countsFor != nil {
		t.Errorf("the place held before = %q, %v, %v", seat, countsFor, err)
	}
	pgExec(t, ctx, pool, `UPDATE seat_holds SET ended_at = $2, end_reason = 'stopped' WHERE id = $1`, kept, seed.now)
	hold := `INSERT INTO seat_holds (crew_id, seat_key, counts_for_key, action_id, started_at) VALUES ($1, $2, $3, $4, $5)`
	for name, counted := range map[string]any{"a place without any seat": nil, "an empty seat to count for": ""} {
		if _, err := pool.Exec(ctx, hold, crew, nil, counted, action, seed.now); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	if _, err := pool.Exec(ctx, hold, crew, "desk", "lead", action, seed.now); err == nil {
		t.Error("a place held for another seat is accepted")
	}
	pgExec(t, ctx, pool, hold, crew, nil, "lead", action, seed.now)
}
