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
		{168, 336},
		{720, 1440},
		{0, OverviewWorkMaxBuckets},
		{-5, OverviewWorkMaxBuckets},
		{10000, OverviewWorkMaxBuckets},
	}
	for _, c := range cases {
		if got := OverviewWorkBuckets(c.windowH); got != c.want {
			t.Errorf("OverviewWorkBuckets(%d) = %d, want %d", c.windowH, got, c.want)
		}
	}
}

func TestOverviewWorkWindowStartAlignsOnHalfHour(t *testing.T) {
	now := time.Date(2026, 12, 22, 21, 47, 13, 0, time.UTC)
	start := OverviewWorkWindowStart(now, 4)
	want := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	if !start.Equal(want) {
		t.Fatalf("start = %s, want %s", start, want)
	}
	if got := OverviewWorkWindowStart(now, 0); !got.Equal(time.Date(2026, 12, 22, 21, 30, 0, 0, time.UTC)) {
		t.Fatalf("start with 0 buckets = %s, want the current half hour", got)
	}
}

func TestLauncherCandidatesFollowLineageAndSkipEmpty(t *testing.T) {
	spawn := map[int64]string{3: "X", 2: "", 1: "Y"}
	got := LauncherCandidates([]int64{3, 2, 1, 9}, spawn)
	want := []string{"X", "Y"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LauncherCandidates = %v, want %v", got, want)
	}
}

func TestLiveLauncherCodeSkipsSelfAndDeadLaunchers(t *testing.T) {
	chain := []string{"B", "A"}
	open := map[string]bool{"X": true, "Y": true, "B": true}
	cases := []struct {
		name       string
		candidates []string
		want       string
	}{
		{"self-designated head falls back to the live ancestor launcher", []string{"B", "Z", "X"}, "X"},
		{"dead launcher is skipped for the next live one", []string{"Z", "Y"}, "Y"},
		{"no candidate alive", []string{"Z", ""}, ""},
		{"only self candidates", []string{"B", "A"}, ""},
		{"empty list", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := LiveLauncherCode(chain, c.candidates, open); got != c.want {
				t.Fatalf("LiveLauncherCode(%v) = %q, want %q", c.candidates, got, c.want)
			}
		})
	}
}

func TestChainWorkSeriesSumsMembersAndClipsToGrid(t *testing.T) {
	perSession := map[int64][]int{
		1: {10, 0, 5},
		2: {1, 2, 3, 4, 99},
	}
	got := ChainWorkSeries(3, perSession, []int64{1, 2, 7})
	want := []int{11, 2, 8}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChainWorkSeries = %v, want %v", got, want)
	}
	empty := ChainWorkSeries(2, nil, nil)
	if empty == nil || !reflect.DeepEqual(empty, []int{0, 0}) {
		t.Fatalf("empty chain = %v, want zeros of length 2", empty)
	}
	if neg := ChainWorkSeries(-1, perSession, []int64{1}); neg == nil || len(neg) != 0 {
		t.Fatalf("negative n = %v, want empty non-nil slice", neg)
	}
}
