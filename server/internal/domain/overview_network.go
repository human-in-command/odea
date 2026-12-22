package domain

import "time"

// OverviewWorkBucketMin is the width, in minutes, of one work bucket of the
// Network overview: the half hour of the forest view.
const OverviewWorkBucketMin = 30

// OverviewWorkMaxBuckets caps the work series of one chain at the last twenty-four
// hours of half hours, whatever the window: longer periods belong to activity/history.
const OverviewWorkMaxBuckets = 48

// OverviewWorkBuckets returns how many half-hour work buckets the overview serves
// for a window of windowH hours. windowH 0 (all time) serves the same last
// twenty-four hours as the longest fixed window.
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

// FirstLiveLauncherHead returns the current head of the first live launcher of a
// chain, or 0 when none is alive. start holds the chain's lineage (the chain head
// first). The walk is breadth first: for each session it looks at its spawn parent,
// and when that parent's chain is not live it keeps climbing, through the parent and
// through the parent's relaunch predecessors, so that a launcher that ended does not
// hide the live launcher above it.
//
// spawnParent and precedent map a session id to its spawn parent and its relaunch
// predecessor (0 or absent when none); headOf maps a session id to the current head
// of its chain. liveHeads is the set of open chain heads the viewer sees; a chain
// whose head is not in it is never shown. ownHead is the head of the chain being
// placed: a chain never launches itself.
func FirstLiveLauncherHead(start []int64, spawnParent, precedent, headOf map[int64]int64, liveHeads map[int64]bool, ownHead int64) int64 {
	visited := make(map[int64]bool, len(start))
	queue := make([]int64, 0, len(start))
	for _, id := range start {
		if !visited[id] {
			visited[id] = true
			queue = append(queue, id)
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if p := spawnParent[id]; p > 0 && !visited[p] {
			visited[p] = true
			if h := headOf[p]; h > 0 && h != ownHead && liveHeads[h] {
				return h
			}
			queue = append(queue, p)
		}
		if prev := precedent[id]; prev > 0 && !visited[prev] {
			visited[prev] = true
			queue = append(queue, prev)
		}
	}
	return 0
}

// ChainWorkSeries sums the work buckets of a chain's sessions into one series of
// n buckets. perSession holds each session's buckets; a missing session counts as
// no work. The result is never nil.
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

// LineageRoot returns the oldest session of sid's relaunch lineage: the key under
// which every session of one chain is grouped, whichever of them is visible.
func LineageRoot(precedent map[int64]int64, sid int64) int64 {
	return lineageRoot(precedent, sid)
}
