package postgres_test

import (
	"testing"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestTheOverviewListsTheCrewsOfItsThreadsAndSessionsPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crew := bench.install(supportPlan(""), nil)
	thread := bench.standing(crew)
	seated, outsider := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crew, "desk", seated)
	pgExec(t, ctx, bench.pool, `INSERT INTO seat_holds (crew_id, counts_for_key, lineage_id, started_at)
		SELECT $1, 'desk', lineage_id, $3 FROM sessions WHERE id = $2`, crew, outsider, bench.now)
	repo := postgres.NewUIRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)

	shows := func(moment string, userID int64, threadIDs, sessionIDs []int64, threads, seats int) {
		t.Helper()
		crews, err := repo.ListOverviewCrews(ctx, userID, threadIDs, sessionIDs)
		if err != nil {
			t.Errorf("%s: %v", moment, err)
			return
		}
		seen := domain.ShowCrews(domain.Actor{Kind: domain.ActorOperator, UserID: userID}, crews)
		if len(seen.ByThread) != threads || len(seen.SeatBySession) != seats {
			t.Errorf("%s: threads %+v, seats %+v, want %d and %d", moment, seen.ByThread, seen.SeatBySession, threads, seats)
		}
	}
	all := []int64{seated, outsider}
	shows("the owner", bench.user, []int64{thread}, all, 1, 1)
	shows("a session alone", bench.user, nil, all, 0, 1)
	shows("a thread alone", bench.user, []int64{thread}, nil, 1, 0)
	shows("nothing asked", bench.user, nil, nil, 0, 0)
	shows("another account", bench.stranger, []int64{thread}, all, 0, 0)
	other, err := bench.crews.CreateCrew(ctx, bench.user, domain.Crew{
		StructureID: bench.create(supportPlan(""), nil), Version: 1, Name: "Depot", Mode: domain.CrewObserves, CreatedAt: bench.now,
	})
	if err != nil {
		t.Fatal(err)
	}
	unplaced := bench.declare("ccccc")
	bench.hold(other, "desk", unplaced)
	pgExec(t, ctx, bench.pool, `UPDATE crews SET content_key_id = 'lost' WHERE id = $1`, other)
	crews, err := repo.ListOverviewCrews(ctx, bench.user, []int64{thread}, []int64{seated, unplaced})
	if err == nil || len(crews) != 1 || crews[0].Crew.CrewID != crew {
		t.Errorf("beside an unreadable crew: %+v, %v, want crew %d and an error", crews, err, crew)
	}
	bench.remove(crew)
	shows("once the crew is removed", bench.user, []int64{thread}, all, 1, 0)
}
