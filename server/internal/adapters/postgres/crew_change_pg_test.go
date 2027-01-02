package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func (bench *structureBench) service() *structuresapp.Service {
	return structuresapp.NewService(postgres.NewTxManager(bench.pool), structuresapp.Stores{
		Structures: bench.structures, Versions: bench.structures, Documents: bench.structures, ThreadAccess: bench.messaging(),
		Crews: bench.crews, Locks: bench.crews, Seats: bench.crews, Loads: bench.crews, Changes: bench.crews, Callers: bench.crews,
		Owners: bench.sessionRepo(), Threads: bench.crews, ThreadEntries: bench.crews, ThreadLinks: bench.crews, CrewDocuments: bench.crews,
		PlanWakeups: bench.crews,
		Agreements:  bench.crews, Relays: bench.crews, Attention: bench.crews, Readable: everyThread{},
		Works:   postgres.NewStructureObservationRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring),
		Waiting: bench.crews, ReadyWaits: bench.crews, Places: bench.crews, Work: bench.crews, ThreadChanges: bench.crews, Occupants: bench.crews, Releases: bench.crews,
		RemovalPreview: bench.crews,
	}, nil, ports.RealClock{})
}

func (bench *structureBench) hold(crew int64, seat domain.SeatKey, session int64) int64 {
	bench.t.Helper()
	hold, err := bench.crews.HoldSeat(bench.ctx, bench.user, crew, seat, session, domain.SeatPlacement{ByOwner: true}, bench.now)
	if err != nil {
		bench.t.Fatalf("hold %s: %v", seat, err)
	}
	return hold
}

func nightPlan() domain.StructurePlan {
	plan := supportPlan("Watch {name}")
	plan.Seats[0].Key, plan.Seats[0].Name = "night", "Night desk"
	plan.Threads[0].Participants[1].Seat = "night"
	plan.Threads[0].Documents = nil
	return plan
}

func TestACrewChangesItsStructureAndLeavesPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service, owner := bench.service(), domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	day, night := bench.create(supportPlan("Greet"), nil), bench.create(nightPlan(), nil)
	installed, err := service.Install(ctx, owner, structuresapp.CrewSetup{StructureID: day, Version: 1, Name: "Shop", Mode: domain.CrewObserves, Reason: "Opening"})
	if err != nil || len(installed.Crews) != 1 {
		t.Fatalf("install: %+v, %v", installed.Crews, err)
	}
	crew, session := installed.Crews[0].ID, bench.declare("aaaaa")
	bench.hold(crew, "desk", session)
	if shown, err := service.Read(ctx, owner, day); err != nil || shown.Crews[0].Held["desk"] != 1 {
		t.Errorf("held = %+v, %v", shown.Crews, err)
	}

	if waiting, err := service.Replace(ctx, owner, crew, night, 1, structuresapp.Decision{}); err != nil || waiting.Record.ID != day || waiting.Crews[0].Waiting == nil {
		t.Errorf("replace a held seat = %+v, %v", waiting.Crews, err)
	}
	bench.open(crew, session)
	if _, err := service.Replace(ctx, owner, crew, night, 1, structuresapp.Decision{IsAppliedNow: true}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	bench.open(crew, session)
	bench.told(session, 2)
	bench.close(session, apiv3.SessionEndStopRequested)
	bench.open(crew)
	bench.hold(crew, "night", bench.declare("bbbbb"))
	if _, err := service.Remove(ctx, owner, crew, structuresapp.Decision{Reason: "Closed", IsAppliedNow: true}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := bench.crews.GetCrew(ctx, bench.user, crew); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a removed crew: %v, want not found", err)
	}
	if left := bench.id(`SELECT count(*) FROM seat_holds WHERE crew_id = $1 AND (ended_at IS NULL OR (end_reason <> 'freed_by_owner' AND seat_key = 'night'))`, crew); left != 0 {
		t.Errorf("%d places are left in the removed crew", left)
	}

	if left, err := service.Changes(ctx, owner, day); err != nil || len(left) != 3 || left[0].Gesture != domain.CrewChangeReplace || left[0].Crews[0].FormerStructureID != day || left[1].Crews[0].State != domain.CrewChangeReplaced ||
		left[2].Gesture != domain.CrewChangeInstall || left[2].Reason != "Opening" || left[2].Crews[0].CrewName != "Shop" || left[2].Crews[0].FormerStructureID != 0 {
		t.Errorf("history of the first structure = %+v, %v", left, err)
	}
	if came, err := service.Changes(ctx, owner, night); err != nil || len(came) != 3 || came[0].Gesture != domain.CrewChangeRemove || came[0].Reason != "Closed" {
		t.Errorf("history of the second structure = %+v, %v", came, err)
	}
}

func TestAFailedLaunchDoesNotComeBackToARemovedCrewPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.crew("Shop")
	target := bench.declare("aaaaa")
	failed, next := bench.launch(target), bench.launch(target)
	if _, err := bench.crews.ReserveSeat(ctx, bench.user, crew, "desk", failed, domain.SeatPlacement{ByOwner: true}, bench.now); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	bench.id(`UPDATE actions SET state = 'failed', finished_at = $2 WHERE id = $1 RETURNING id`, failed, bench.now)
	removedAt := bench.now
	stored, err := bench.crews.GetCrew(ctx, bench.user, crew)
	stored.RemovedAt = &removedAt
	if err != nil || bench.crews.UpdateCrew(ctx, stored) != nil {
		t.Fatalf("remove the crew: %v", err)
	}
	if err := bench.launches().RepeatSeatReservation(ctx, failed, next, bench.now); err != nil {
		t.Errorf("launch again: %v", err)
	}
	if kept := bench.id(`SELECT count(*) FROM seat_holds WHERE crew_id = $1 AND ended_at IS NULL`, crew); kept != 0 {
		t.Errorf("the removed crew holds %d places", kept)
	}
}

func TestTheCallerOfAStructurePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.crew("Shop")
	first, second := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, "desk", first)
	bench.handOver(first, second)
	caller, err := bench.crews.GetStructureCaller(ctx, bench.user, second)
	if err != nil || caller.IsOwner || caller.IsLiaison || caller.CrewID != crew || caller.Seat != "desk" || len(caller.Sessions) != 2 || caller.Sessions[0] != first || caller.Sessions[1] != second {
		t.Errorf("caller = %+v, %v", caller, err)
	}
	third := bench.declare("ccccc")
	alone, err := bench.crews.GetStructureCaller(ctx, bench.user, third)
	if err != nil || alone.CrewID != 0 || alone.Seat != "" || alone.IsLiaison || len(alone.Sessions) != 1 {
		t.Errorf("a session alone = %+v, %v", alone, err)
	}
	bench.designate(third)
	if liaison, err := bench.crews.GetStructureCaller(ctx, bench.user, third); err != nil || !liaison.IsLiaison {
		t.Errorf("a liaison = %+v, %v", liaison, err)
	}
	if _, err := bench.crews.GetStructureCaller(ctx, bench.stranger, second); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("as another user: %v, want not found", err)
	}
}

func TestTwoAgentsInstallOneCrewOnARepositoryPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service := bench.service()
	repository := bench.id(`INSERT INTO repositories (owner_user_id, canonical_key, display_name) VALUES ($1, 'example/shop', 'shop') RETURNING id`, bench.user)
	answers := make(chan error, 2)
	for _, code := range []string{"aaaaa", "bbbbb"} {
		structure := bench.create(supportPlan(""), nil)
		if err := bench.structures.ValidateStructureVersion(ctx, bench.user, structure, 1, bench.now); err != nil {
			t.Fatalf("validate: %v", err)
		}
		agent := domain.Actor{Kind: domain.ActorSession, UserID: bench.user, SessionID: bench.declare(code)}
		go func() {
			_, err := service.Install(ctx, agent, structuresapp.CrewSetup{StructureID: structure, Version: 1, RepositoryID: &repository, Name: "Shop", Mode: domain.CrewObserves})
			answers <- err
		}()
	}
	installed := 0
	for range 2 {
		select {
		case err := <-answers:
			if err == nil {
				installed++
			}
		case <-time.After(30 * time.Second):
			t.Fatal("the two installs block each other")
		}
	}
	if crews, err := bench.crews.ListCrews(context.WithoutCancel(ctx), bench.user); installed != 1 || err != nil || len(crews) != 1 {
		t.Errorf("%d installs went through, crews %+v, %v", installed, crews, err)
	}
}

func (bench *structureBench) waitForALock() error {
	for {
		var waiting int
		if err := bench.pool.QueryRow(bench.ctx, `
			SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
		`).Scan(&waiting); err != nil || waiting > 0 {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestALaunchThatWaitsForARemovedCrewKeepsNoPlacePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service, owner := bench.service(), domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	crew, lead := bench.team(), bench.declare("aaaaa")
	bench.hold(crew, "lead", lead)
	launch := domain.SeatLaunch{ActionID: bench.launch(lead), LauncherSessionID: lead}
	launches, reserved := bench.launches(), make(chan error, 1)
	if err := postgres.NewTxManager(bench.pool).WithinTx(ctx, func(txCtx context.Context) error {
		if _, err := service.Remove(txCtx, owner, crew, structuresapp.Decision{IsAppliedNow: true}); err != nil {
			return err
		}
		go func() {
			hold, err := launches.ReserveLaunchedSeat(ctx, launch, bench.now)
			if err == nil && hold != nil {
				err = errors.New("a place was reserved in a removed crew")
			}
			reserved <- err
		}()
		return bench.waitForALock()
	}); err != nil {
		t.Fatalf("remove the crew: %v", err)
	}
	if err := <-reserved; err != nil {
		t.Errorf("launch: %v", err)
	}
	if left := bench.id(`SELECT count(*) FROM seat_holds WHERE crew_id = $1 AND ended_at IS NULL`, crew); left != 0 {
		t.Errorf("the removed crew holds %d places", left)
	}
}

func TestASessionThatArrivesDuringAChangeIsToldPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service, owner := bench.service(), domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	crew, lead := bench.team(), bench.declare("aaaaa")
	bench.hold(crew, "lead", lead)
	action, _ := bench.launchInto(lead, "desk")
	arriving, launches, removed := bench.declare("bbbbb"), bench.launches(), make(chan error, 1)
	if err := postgres.NewTxManager(bench.pool).WithinTx(ctx, func(txCtx context.Context) error {
		if _, err := launches.SeatLaunchedSession(txCtx, action, arriving, bench.now); err != nil {
			return err
		}
		go func() {
			_, err := service.Remove(ctx, owner, crew, structuresapp.Decision{IsAppliedNow: true})
			removed <- err
		}()
		return bench.waitForALock()
	}); err != nil {
		t.Fatalf("arrive: %v", err)
	}
	if err := <-removed; err != nil {
		t.Fatalf("remove the crew: %v", err)
	}
	if left := bench.id(`SELECT count(*) FROM seat_holds WHERE crew_id = $1 AND ended_at IS NULL AND stops_since IS NULL`, crew); left != 0 {
		t.Errorf("the removed crew still holds %d non-stopping places", left)
	}
	if stopping := bench.id(`SELECT count(*) FROM seat_holds WHERE crew_id = $1 AND ended_at IS NULL AND stops_since IS NOT NULL`, crew); stopping != 1 {
		t.Errorf("the removed crew has %d stopping launched places, want 1", stopping)
	}
	bench.told(arriving, 1)
	bench.told(lead, 1)
}

type everyThread struct{}

func (everyThread) LoadThread(context.Context, int64) (domain.Thread, error) {
	return domain.Thread{}, nil
}

func (everyThread) CanReadThread(context.Context, domain.Actor, int64) (bool, error) {
	return true, nil
}
