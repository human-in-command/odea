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

// launcherGraph builds the maps of FirstLiveLauncherHead from (session, spawn parent,
// predecessor, chain head) quadruples; zero means none.
type launcherNode struct{ id, spawn, prev, head int64 }

func launcherMaps(nodes ...launcherNode) (spawn, prec, headOf map[int64]int64) {
	spawn, prec, headOf = map[int64]int64{}, map[int64]int64{}, map[int64]int64{}
	for _, n := range nodes {
		spawn[n.id], prec[n.id], headOf[n.id] = n.spawn, n.prev, n.head
	}
	return spawn, prec, headOf
}

func TestFirstLiveLauncherHeadEdgeCases(t *testing.T) {
	// Session 2 is the head of its chain; its spawn parent is the head 10 of a live chain.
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
	// A relaunched session records itself as its spawn parent.
	spawn, prec, headOf := launcherMaps(launcherNode{id: 2, spawn: 2, head: 2})
	if got := FirstLiveLauncherHead([]int64{2}, spawn, prec, headOf, map[int64]bool{2: true}, 2); got != 0 {
		t.Fatalf("self-designated session got launcher %d, want none", got)
	}
}

func TestFirstLiveLauncherHeadClimbsPastEndedLauncher(t *testing.T) {
	// CHEF(10) launches MID(20), which ended; MID launches DEV(2), which is open.
	spawn, prec, headOf := launcherMaps(
		launcherNode{id: 2, spawn: 20, head: 2},
		launcherNode{id: 20, spawn: 10, head: 20},
		launcherNode{id: 10, head: 10},
	)
	live := map[int64]bool{2: true, 10: true}
	if got := FirstLiveLauncherHead([]int64{2}, spawn, prec, headOf, live, 2); got != 10 {
		t.Fatalf("DEV's launcher = %d, want CHEF 10 through the ended MID", got)
	}
}

func TestFirstLiveLauncherHeadFollowsRelaunchedLauncher(t *testing.T) {
	// CHEF_ANCIEN(1) launched DEV(2), then CHEF_NOUVEAU(11) took over: the launcher is
	// the current head 11, even though the old session left the window.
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
	// DEV(2) was relaunched from DEV0(3); DEV0 was launched by MID(20), ended, which
	// was launched by CHEF(10), alive.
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

func TestChainWorkSeriesSumsMembersAndClipsToGrid(t *testing.T) {
	perSession := map[int64][]int{
		1: {10, 0, 5},
		2: {1, 2, 3, 4, 99},
	}
	got := ChainWorkSeries(3, perSession, []int64{1, 2, 7})
	if want := []int{11, 2, 8}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ChainWorkSeries = %v, want %v", got, want)
	}
	if empty := ChainWorkSeries(2, nil, nil); empty == nil || !reflect.DeepEqual(empty, []int{0, 0}) {
		t.Fatalf("empty chain = %v, want zeros of length 2", empty)
	}
	if neg := ChainWorkSeries(-1, perSession, []int64{1}); neg == nil || len(neg) != 0 {
		t.Fatalf("negative n = %v, want empty non-nil slice", neg)
	}
}
