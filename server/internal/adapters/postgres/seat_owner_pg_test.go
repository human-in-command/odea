package postgres_test

import (
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func (bench *structureBench) ownerAction() int64 {
	bench.t.Helper()
	return bench.launch(bench.declare("zzzzz"))
}

func (bench *structureBench) ownerLaunch(crew, action int64, seat domain.SeatKey) (*domain.LaunchedSeat, error) {
	return bench.launches().ReserveLaunchedSeat(bench.ctx, domain.SeatLaunch{
		ActionID: action, OwnerUserID: bench.user, CrewID: crew, Seat: seat,
	}, bench.now)
}

func TestOwnerLaunchesIntoTheTopSeatPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, action := bench.team(), bench.ownerAction()
	hold, err := bench.ownerLaunch(crew, action, "lead")
	if err != nil || hold == nil || hold.Seat != "lead" {
		t.Fatalf("reserve the top seat: %+v, %v", hold, err)
	}
	lead := bench.arrive(action, "aaaaa")
	if key, crewID, err := bench.crews.GetSessionSeat(ctx, bench.user, lead); err != nil || key != "lead" || crewID != crew {
		t.Errorf("seat of the session = %q, %d, %v", key, crewID, err)
	}
	if key, _, err := bench.crews.GetSessionSeat(ctx, bench.user+1, lead); err != nil || key != "" {
		t.Errorf("seat seen by another account = %q, %v", key, err)
	}
	if _, below := bench.launchInto(lead, "desk"); below == nil || below.Seat != "desk" {
		t.Errorf("the session of the top seat launches below: %+v", below)
	}
}

func TestOwnerLaunchIntoASeatIsRefusedPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, action := bench.team(), bench.ownerAction()
	for name, tc := range map[string]struct {
		launch domain.SeatLaunch
		want   error
	}{
		"another account": {domain.SeatLaunch{ActionID: action, OwnerUserID: bench.user + 1, CrewID: crew, Seat: "lead"}, domain.ErrNotFound},
		"an unknown seat": {domain.SeatLaunch{ActionID: action, OwnerUserID: bench.user, CrewID: crew, Seat: "gone"}, domain.ErrSeatNotPlanned},
	} {
		if err := bench.launches().CheckLaunchedSeat(ctx, tc.launch); !errors.Is(err, tc.want) {
			t.Errorf("%s: check = %v, want %v", name, err, tc.want)
		}
		if _, err := bench.launches().ReserveLaunchedSeat(ctx, tc.launch, bench.now); !errors.Is(err, tc.want) {
			t.Errorf("%s: reserve = %v, want %v", name, err, tc.want)
		}
	}
	if holds, err := bench.crews.ListSeatHolds(ctx, bench.user, crew); err != nil || len(holds) != 0 {
		t.Errorf("holds = %+v, %v", holds, err)
	}
}

func TestFailedOwnerLaunchFreesThePlacePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew, action := bench.team(), bench.ownerAction()
	hold, err := bench.ownerLaunch(crew, action, "lead")
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	bench.id(`UPDATE actions SET state = 'failed', finished_at = $2 WHERE id = $1 RETURNING id`, action, bench.now)
	if _, err := postgres.NewWorkerRepo(bench.pool).FreeUnclaimedSeats(ctx, bench.now.Add(time.Minute), bench.now.Add(time.Minute)); err != nil {
		t.Fatalf("free: %v", err)
	}
	bench.ended(crew, hold.ID, domain.SeatHoldLaunchFailed)
}

func TestTheOwnerSeatsPastTheNumberAndAtAnUnknownLevelPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.crewOf(1)
	bench.seat(crew, bench.declare("aaaaa"))
	bench.seat(crew, bench.declare("bbbbb"))
	if _, err := bench.ownerLaunch(crew, bench.ownerAction(), "desk"); err != nil {
		t.Fatalf("launch into a full seat: %v", err)
	}
	if holds, err := bench.crews.ListSeatHolds(ctx, bench.user, crew); err != nil || len(holds) != 3 {
		t.Errorf("holds = %+v, %v", holds, err)
	}
}
