package domain

import "time"

// OverviewWorkBucketMin is the width, in minutes, of one work bucket of the
// Network overview: the half hour of the forest view.
const OverviewWorkBucketMin = 30

// OverviewWorkMaxBuckets caps the work series of one session at thirty days of
// half hours, so an all-time window never grows the payload without bound.
const OverviewWorkMaxBuckets = 1440

// OverviewWorkBuckets returns how many half-hour work buckets the overview
// serves for a window of windowH hours. windowH 0 is the all-time window: it
// serves the last OverviewWorkMaxBuckets half hours.
func OverviewWorkBuckets(windowH int) int {
	if windowH <= 0 {
		return OverviewWorkMaxBuckets
	}
	n := windowH * 60 / OverviewWorkBucketMin
	if n < 1 {
		return 1
	}
	if n > OverviewWorkMaxBuckets {
		return OverviewWorkMaxBuckets
	}
	return n
}

// OverviewWorkWindowStart returns the start of the n-bucket half-hour grid that
// ends with the half hour containing now. The grid is aligned on UTC half hours.
func OverviewWorkWindowStart(now time.Time, buckets int) time.Time {
	step := OverviewWorkBucketMin * time.Minute
	last := now.UTC().Truncate(step)
	if buckets < 1 {
		buckets = 1
	}
	return last.Add(-time.Duration(buckets-1) * step)
}

// LauncherCandidates returns the spawn parent codes along a relaunch lineage, in
// lineage order (the session first, then its predecessors). A session without a
// spawn parent contributes nothing.
func LauncherCandidates(lineage []int64, spawnParentByID map[int64]string) []string {
	out := make([]string, 0, len(lineage))
	for _, id := range lineage {
		if code := spawnParentByID[id]; code != "" {
			out = append(out, code)
		}
	}
	return out
}

// LiveLauncherCode returns the code of the launcher a session chain shows: the
// first candidate, in order, that names an open session outside the chain. A
// candidate that designates a session of the chain itself is skipped: a
// relaunched session can record itself as its own spawn parent. openCodes holds
// the codes of the open sessions the viewer sees. It returns "" when no launcher
// is alive.
func LiveLauncherCode(chainCodes, candidates []string, openCodes map[string]bool) string {
	inChain := make(map[string]struct{}, len(chainCodes))
	for _, code := range chainCodes {
		inChain[code] = struct{}{}
	}
	for _, code := range candidates {
		if code == "" {
			continue
		}
		if _, own := inChain[code]; own {
			continue
		}
		if openCodes[code] {
			return code
		}
	}
	return ""
}

// ChainWorkSeries sums the work buckets of a chain's sessions into one series of
// n buckets. perSession holds each session's buckets; a missing session counts
// as no work. The result is never nil.
func ChainWorkSeries(n int, perSession map[int64][]int, members []int64) []int {
	if n < 0 {
		n = 0
	}
	out := make([]int, n)
	for _, id := range members {
		series := perSession[id]
		for i := 0; i < n && i < len(series); i++ {
			out[i] += series[i]
		}
	}
	return out
}
