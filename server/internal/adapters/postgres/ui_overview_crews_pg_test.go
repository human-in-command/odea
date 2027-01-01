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
	bench.remove(crew)
	shows("once the crew is removed", bench.user, []int64{thread}, all, 1, 0)
}
