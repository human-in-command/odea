package domain

import (
	"reflect"
	"testing"
	"time"
)

func TestOverviewWorkBuckets(t *testing.T) {
	cases := []struct {
		windowH int
		want    int
	}{
		{3, 6},
		{24, 48},
		{168, OverviewWorkMaxBuckets},
		{720, OverviewWorkMaxBuckets},
		{0, OverviewWorkMaxBuckets},
		{-5, OverviewWorkMaxBuckets},
	}
	for _, c := range cases {
		if got := OverviewWorkBuckets(c.windowH); got != c.want {
			t.Errorf("OverviewWorkBuckets(%d) = %d, want %d", c.windowH, got, c.want)
		}
	}
}

func TestOverviewWorkWindowStartAlignsOnHalfHour(t *testing.T) {
	now := time.Date(2026, 12, 22, 21, 47, 13, 0, time.UTC)
	if got := OverviewWorkWindowStart(now, 4); !got.Equal(time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)) {
		t.Fatalf("start = %s, want 20:00", got)
	}
	if got := OverviewWorkWindowStart(now, 0); !got.Equal(time.Date(2026, 12, 22, 21, 30, 0, 0, time.UTC)) {
		t.Fatalf("start with 0 buckets = %s, want the current half hour", got)
	}
}

// launcherNode is one row of a launcher graph; zero means none.
type launcherNode struct{ id, spawn, prev, head int64 }

func launcherMaps(nodes ...launcherNode) (spawn, prec, headOf map[int64]int64) {
	spawn, prec, headOf = map[int64]int64{}, map[int64]int64{}, map[int64]int64{}
	for _, n := range nodes {
		spawn[n.id], prec[n.id], headOf[n.id] = n.spawn, n.prev, n.head
	}
	return spawn, prec, headOf
}

func TestFirstLiveLauncherHeadEdgeCases(t *testing.T) {
	spawn, prec, headOf := launcherMaps(
		launcherNode{id: 2, spawn: 10, head: 2},
		launcherNode{id: 10, head: 10},
	)
	if got := FirstLiveLauncherHead([]int64{2}, spawn, prec, headOf, map[int64]bool{2: true, 10: true}, 2); got != 10 {
		t.Fatalf("direct live launcher = %d, want 10", got)
	}
	if got := FirstLiveLauncherHead([]int64{2}, spawn, prec, headOf, map[int64]bool{2: true}, 2); got != 0 {
		t.Fatalf("launcher not visible must give none, got %d", got)
	}
}

func TestFirstLiveLauncherHeadNeverSelf(t *testing.T) {
	spawn, prec, headOf := launcherMaps(launcherNode{id: 2, spawn: 2, head: 2})
	if got := FirstLiveLauncherHead([]int64{2}, spawn, prec, headOf, map[int64]bool{2: true}, 2); got != 0 {
		t.Fatalf("self-designated session got launcher %d, want none", got)
	}
}

func TestFirstLiveLauncherHeadClimbsPastEndedLauncher(t *testing.T) {
	spawn, prec, headOf := launcherMaps(
		launcherNode{id: 2, spawn: 20, head: 2},
		launcherNode{id: 20, spawn: 10, head: 20},
		launcherNode{id: 10, head: 10},
	)
	if got := FirstLiveLauncherHead([]int64{2}, spawn, prec, headOf, map[int64]bool{2: true, 10: true}, 2); got != 10 {
		t.Fatalf("DEV's launcher = %d, want CHEF 10 through the ended MID", got)
	}
}

func TestFirstLiveLauncherHeadFollowsRelaunchedLauncher(t *testing.T) {
	spawn, prec, headOf := launcherMaps(
		launcherNode{id: 2, spawn: 1, head: 2},
		launcherNode{id: 1, head: 11},
		launcherNode{id: 11, prev: 1, head: 11},
	)
	if got := FirstLiveLauncherHead([]int64{2}, spawn, prec, headOf, map[int64]bool{2: true, 11: true}, 2); got != 11 {
		t.Fatalf("relaunched launcher = %d, want the current head 11", got)
	}
}

func TestFirstLiveLauncherHeadCoversLauncherOfLauncherAndPredecessors(t *testing.T) {
	spawn, prec, headOf := launcherMaps(
		launcherNode{id: 2, prev: 3, spawn: 0, head: 2},
		launcherNode{id: 3, spawn: 20, head: 2},
		launcherNode{id: 20, spawn: 10, head: 20},
		launcherNode{id: 10, head: 10},
	)
	if got := FirstLiveLauncherHead([]int64{2, 3}, spawn, prec, headOf, map[int64]bool{2: true, 10: true}, 2); got != 10 {
		t.Fatalf("launcher through predecessor and ended MID = %d, want 10", got)
	}
}

func TestFirstLiveLauncherHeadNoneAlive(t *testing.T) {
	spawn, prec, headOf := launcherMaps(
		launcherNode{id: 2, spawn: 20, head: 2},
		launcherNode{id: 20, head: 20},
	)
	if got := FirstLiveLauncherHead([]int64{2}, spawn, prec, headOf, map[int64]bool{2: true}, 2); got != 0 {
		t.Fatalf("no live launcher = %d, want 0", got)
	}
}

// bySession groups work rows by session, as the caller indexes them.
func bySession(rows ...WorkBucket) map[int64][]WorkBucket {
	out := make(map[int64][]WorkBucket)
	for _, w := range rows {
		out[w.SessionID] = append(out[w.SessionID], w)
	}
	return out
}

func TestOwnedChainWorkSeriesCountsOnlyTheHeadOwnersWork(t *testing.T) {
	// Head 2 is owned by user 1. Its predecessor 1 is owned by user 1 too and counts.
	// Predecessor 9 is owned by user 9 (another user's session in a shared chain): its
	// work must not show up in user 1's chain. Session 3 is not a member of the chain.
	rows := bySession(
		WorkBucket{SessionID: 2, OwnerUserID: 1, Bucket: 0, Seconds: 10},
		WorkBucket{SessionID: 1, OwnerUserID: 1, Bucket: 0, Seconds: 5},
		WorkBucket{SessionID: 1, OwnerUserID: 1, Bucket: 2, Seconds: 7},
		WorkBucket{SessionID: 9, OwnerUserID: 9, Bucket: 0, Seconds: 100},
		WorkBucket{SessionID: 9, OwnerUserID: 9, Bucket: 1, Seconds: 100},
		WorkBucket{SessionID: 3, OwnerUserID: 1, Bucket: 0, Seconds: 50},
	)
	got := OwnedChainWorkSeries(3, rows, 1, []int64{2, 1, 9})
	if want := []int{15, 0, 7}; !reflect.DeepEqual(got, want) {
		t.Fatalf("OwnedChainWorkSeries = %v, want %v (other owner's work and non-members excluded)", got, want)
	}
}

func TestOwnedChainWorkSeriesEmptyIsZerosNotNil(t *testing.T) {
	if got := OwnedChainWorkSeries(2, nil, 1, nil); got == nil || !reflect.DeepEqual(got, []int{0, 0}) {
		t.Fatalf("empty chain = %v, want zeros of length 2", got)
	}
	if got := OwnedChainWorkSeries(-1, nil, 1, nil); got == nil || len(got) != 0 {
		t.Fatalf("negative n = %v, want empty non-nil slice", got)
	}
}
