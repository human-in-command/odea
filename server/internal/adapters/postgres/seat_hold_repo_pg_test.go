package postgres_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func (bench *structureBench) launch(target int64) int64 {
	bench.t.Helper()
	return bench.id(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth) VALUES ($1, $2, 'human', 'alice', 1) RETURNING id`, domain.ActionTypeSessionSpawn, target)
}

func (bench *structureBench) crew(name string) int64 {
	bench.t.Helper()
	crew, err := bench.crews.CreateCrew(bench.ctx, bench.user, domain.Crew{
		StructureID: bench.create(supportPlan(""), nil), Version: 1, Name: name, Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		bench.t.Fatalf("create the crew %q: %v", name, err)
	}
	return crew
}

func (bench *structureBench) count(owner, crew int64) (counts map[domain.SeatKey]int, err error) {
	err = postgres.NewTxManager(bench.pool).WithinTx(bench.ctx, func(txCtx context.Context) error {
		counts, err = bench.crews.LockOpenSeatHolds(txCtx, owner, crew)
		return err
	})
	return counts, err
}

func (bench *structureBench) open(crew int64, want ...int64) {
	bench.t.Helper()
	holds, err := bench.crews.ListSeatHolds(bench.ctx, bench.user, crew)
	if err != nil {
		bench.t.Fatalf("list the holds of crew %d: %v", crew, err)
	}
	var open []int64
	for _, hold := range holds {
		if hold.EndedAt == nil && hold.SessionID != nil {
			open = append(open, *hold.SessionID)
		}
	}
	if !slices.Equal(open, want) {
		bench.t.Errorf("crew %d is held by %v, want %v", crew, open, want)
	}
}

func TestSeatHoldsFollowTheLineagePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	structure := bench.create(supportPlan(""), nil)
	repository := bench.id(`INSERT INTO repositories (owner_user_id, canonical_key, display_name) VALUES ($1, 'example/shop', 'shop') RETURNING id`, bench.user)
	var crews []int64
	for _, name := range []string{"Shop", "Shop at night"} {
		crew, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{StructureID: structure, Version: 1, RepositoryID: &repository, Name: name, Mode: domain.CrewObserves, CreatedAt: bench.now})
		if err != nil {
			t.Fatalf("create the crew %q: %v", name, err)
		}
		crews = append(crews, crew)
	}
	crew, err := bench.crews.GetCrew(ctx, bench.user, crews[1])
	if err != nil || crew.Name != "Shop at night" || crew.Mode != domain.CrewObserves || crew.Version != 1 || crew.RepositoryID == nil || *crew.RepositoryID != repository {
		t.Fatalf("crew = %+v, %v", crew, err)
	}

	first, colleague := bench.declare("aaaaa"), bench.declare("bbbbb")
	hold := func(crew, session int64) (int64, error) {
		return bench.crews.HoldSeat(ctx, bench.user, crew, "desk", session, domain.SeatPlacement{ByOwner: true}, bench.now)
	}
	kept, err := hold(crews[0], first)
	if err != nil {
		t.Fatalf("first hold: %v", err)
	}
	if _, err := hold(crews[0], colleague); err != nil {
		t.Fatalf("a second session in the same seat: %v", err)
	}
	if _, err := hold(crews[1], first); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("a second seat for one session: %v, want a conflict", err)
	}

	successor := bench.declare("ccccc")
	bench.handOver(first, successor)
	if _, err := hold(crews[1], successor); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("a second seat for the successor: %v, want a conflict", err)
	}
	if _, err := hold(crews[1], first); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a seat for a former relay: %v, want not found", err)
	}
	holds, err := bench.crews.ListSeatHolds(ctx, bench.user, crews[0])
	if err != nil || len(holds) != 2 || holds[0].ID != kept || *holds[0].SessionID != successor || holds[0].EndedAt != nil || *holds[1].SessionID != colleague {
		t.Fatalf("holds after the handoff = %+v, %v", holds, err)
	}

	later := bench.now.Add(time.Hour)
	if err := bench.crews.EndSeatHold(ctx, bench.user, kept, domain.SeatHoldFreedByOwner, later); err != nil {
		t.Fatalf("free the place: %v", err)
	}
	if err := bench.crews.EndSeatHold(ctx, bench.user, kept, domain.SeatHoldStopped, later); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("end a hold twice: %v, want not found", err)
	}
	if _, err := hold(crews[1], successor); err != nil {
		t.Errorf("a new seat after the former one is freed: %v", err)
	}
	holds, err = bench.crews.ListSeatHolds(ctx, bench.user, crews[0])
	if err != nil || len(holds) != 2 || holds[0].End != domain.SeatHoldFreedByOwner || holds[0].EndedAt == nil ||
		!holds[0].EndedAt.Equal(later) || !holds[0].StartedAt.Equal(bench.now) || holds[1].End != "" {
		t.Errorf("history of the holds = %+v, %v", holds, err)
	}

	bench.end(colleague, "session_left")
	if _, err := hold(crews[1], colleague); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a seat for an ended session: %v, want not found", err)
	}
}

func TestSuccessorKeepsOnePlacePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	shop, night := bench.crew("Shop"), bench.crew("Shop at night")
	hold := func(crew, session int64) int64 {
		t.Helper()
		id, err := bench.crews.HoldSeat(ctx, bench.user, crew, "desk", session, domain.SeatPlacement{ByOwner: true}, bench.now)
		if err != nil {
			t.Fatalf("hold a seat of crew %d for %d: %v", crew, session, err)
		}
		return id
	}

	seated, heir := bench.declare("aaaaa"), bench.declare("bbbbb")
	hold(shop, seated)
	dropped := hold(night, heir)
	bench.handOver(seated, heir)
	bench.open(shop, heir)
	bench.open(night)
	ended, err := bench.crews.ListSeatHolds(ctx, bench.user, night)
	if err != nil || len(ended) != 1 || ended[0].ID != dropped || ended[0].End != domain.SeatHoldMerged || *ended[0].SessionID != heir {
		t.Errorf("the own place of the successor = %+v, %v", ended, err)
	}

	standing, launched := bench.declare("ccccc"), bench.declare("ddddd")
	hold(night, launched)
	bench.handOver(standing, launched)
	bench.open(night, launched)

	resumed := bench.declare("eeeee")
	given := hold(shop, resumed)
	if err := postgres.NewSessionRepo(bench.pool).LinkResumedSession(ctx, heir, resumed, bench.now); err != nil {
		t.Fatalf("resume a session that holds a seat: %v", err)
	}
	bench.open(shop, resumed)
	held, err := bench.crews.ListSeatHolds(ctx, bench.user, shop)
	if err != nil || len(held) != 2 || held[1].ID != given || held[1].End != domain.SeatHoldMerged {
		t.Errorf("the own place of the resumed session = %+v, %v", held, err)
	}

	stale := bench.declare("fffff")
	if err := postgres.NewSessionRepo(bench.pool).LinkResumedSession(ctx, seated, stale, bench.now); err != nil {
		t.Fatalf("resume a former relay: %v", err)
	}
	bench.open(shop, resumed)
}

func TestLaunchReservesAPlacePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	shop := bench.crew("Shop")
	launcher := bench.declare("aaaaa")
	action, late := bench.launch(launcher), bench.launch(launcher)
	reserved, err := bench.crews.ReserveSeat(ctx, bench.user, shop, "desk", action, domain.SeatPlacement{ByOwner: true}, bench.now)
	if err != nil {
		t.Fatalf("reserve a place: %v", err)
	}
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, shop, "desk", action, domain.SeatPlacement{ByOwner: true}, bench.now); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("reserve twice for one launch: %v, want a conflict", err)
	}
	counts, err := bench.count(bench.user, shop)
	if err != nil || counts["desk"] != 1 {
		t.Errorf("a reserved place counts as %v, %v", counts, err)
	}
	if counts, err := bench.crews.LockOpenSeatHolds(ctx, bench.user, shop); err == nil {
		t.Errorf("counting without a transaction locks nothing, yet it answers %v", counts)
	}

	arrived := bench.declare("bbbbb")
	for range 2 {
		if arrival, err := bench.launches().SeatLaunchedSession(ctx, action, arrived, bench.now); err != nil || arrival.Lost {
			t.Fatalf("fill the reserved place: %+v, %v", arrival, err)
		}
	}
	holds, err := bench.crews.ListSeatHolds(ctx, bench.user, shop)
	if err != nil || len(holds) != 1 || holds[0].ID != reserved || holds[0].SessionID == nil || *holds[0].SessionID != arrived || *holds[0].ActionID != action {
		t.Errorf("the filled place = %+v, %v", holds, err)
	}

	expired, err := bench.crews.ReserveSeat(ctx, bench.user, shop, "desk", late, domain.SeatPlacement{ByOwner: true}, bench.now)
	if err != nil {
		t.Fatalf("reserve a second place: %v", err)
	}
	if failed, err := postgres.NewWorkerRepo(bench.pool).FailOrphanAction(ctx, late, domain.ActionStateRequested, []byte(`{}`), bench.now); err != nil || !failed {
		t.Fatalf("expire the launch: %v, %v", failed, err)
	}
	holds, err = bench.crews.ListSeatHolds(ctx, bench.user, shop)
	if err != nil || len(holds) != 2 || holds[1].ID != expired || holds[1].End != domain.SeatHoldLaunchFailed {
		t.Errorf("the place of an expired launch = %+v, %v", holds, err)
	}
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, shop, "desk", late, domain.SeatPlacement{ByOwner: true}, bench.now); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("reserve for a launch already over: %v, want not found", err)
	}
	if failed, err := postgres.NewWorkerRepo(bench.pool).FailOrphanAction(ctx, action, domain.ActionStateRequested, []byte(`{}`), bench.now); err != nil || !failed {
		t.Fatalf("end the launch of a seated session: %v, %v", failed, err)
	}
	bench.open(shop, arrived)
	latecomer := bench.declare("ccccc")
	if arrival, err := bench.launches().SeatLaunchedSession(ctx, late, latecomer, bench.now); err != nil || arrival.Lost {
		t.Errorf("a late session gets its place back: %+v, %v", arrival, err)
	}
	bench.open(shop, arrived, latecomer)

	again := bench.launch(launcher)
	second, err := bench.crews.ReserveSeat(ctx, bench.user, shop, "desk", again, domain.SeatPlacement{ByOwner: true}, bench.now)
	if err != nil {
		t.Fatalf("reserve a place for a seated session: %v", err)
	}
	if arrival, err := bench.launches().SeatLaunchedSession(ctx, again, arrived, bench.now); err != nil || arrival.Lost {
		t.Errorf("a seated session arrives again: %+v, %v", arrival, err)
	}
	bench.ended(shop, second, domain.SeatHoldMerged)
	bench.open(shop, arrived, latecomer)

	silent, office := bench.launch(launcher), bench.crew("Office")
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, shop, "billing", silent, domain.SeatPlacement{ByOwner: true}, bench.now); !errors.Is(err, domain.ErrSeatNotPlanned) {
		t.Errorf("reserve a seat out of the plan: %v, want a refusal", err)
	}
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, office, "desk", silent, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Fatalf("reserve a place in another crew: %v", err)
	}
	pgExec(t, ctx, bench.pool, `UPDATE actions SET state = 'done', finished_at = $2 WHERE id = $1`, silent, bench.now)
	if counts, err := bench.count(bench.user, office); err != nil || counts["desk"] != 1 {
		t.Errorf("a launch done without a session keeps its place, got %v, %v", counts, err)
	}
	for _, sweep := range []struct {
		before time.Time
		freed  int
	}{{bench.now, 0}, {bench.now.Add(time.Second), 1}} {
		if freed, err := postgres.NewWorkerRepo(bench.pool).FreeUnclaimedSeats(ctx, sweep.before, bench.now); err != nil || freed != sweep.freed {
			t.Errorf("places without a session freed before %v: %d, %v, want %d", sweep.before, freed, err, sweep.freed)
		}
	}

	unrelated := bench.session(bench.claude, "", nil)
	if _, err := bench.crews.HoldSeat(ctx, bench.user, shop, "desk", unrelated, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Errorf("a session without a lineage takes a place: %v", err)
	}
}

func TestCountingPlacesWaitsForTheCrewPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	shop := bench.crew("Shop")
	sessions := []int64{bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc")}
	tx := postgres.NewTxManager(bench.pool)
	failures := make([]error, len(sessions))
	var wait sync.WaitGroup
	for index, session := range sessions {
		wait.Go(func() {
			failures[index] = tx.WithinTx(ctx, func(txCtx context.Context) error {
				counts, err := bench.crews.LockOpenSeatHolds(txCtx, bench.user, shop)
				if err != nil || counts["desk"] >= 1 {
					return err
				}
				_, err = bench.crews.HoldSeat(txCtx, bench.user, shop, "desk", session, domain.SeatPlacement{ByOwner: true}, bench.now)
				return err
			})
		})
	}
	wait.Wait()
	if err := errors.Join(failures...); err != nil {
		t.Fatalf("launch at the same time: %v", err)
	}
	counts, err := bench.count(bench.user, shop)
	if err != nil || counts["desk"] != 1 {
		t.Errorf("one place at most, got %v, %v", counts, err)
	}
}
