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

// WorkBucket is the working seconds one session logged in one half-hour bucket,
// with the user who owns the session's machine.
type WorkBucket struct {
	SessionID   int64
	OwnerUserID int64
	Bucket      int
	Seconds     int
	// ContextTokens is the last prompt size measured in the bucket, nil when none was,
	// and ContextAt the minute it was measured in.
	ContextTokens *int64
	ContextAt     time.Time
}

// OwnedChainWorkSeries sums the work of a chain into one series of n buckets. bySession
// holds each session's work rows, indexed once by the caller, so a chain reads only its
// own members. Only the work of sessions owned by the chain head's owner counts: a
// relaunch predecessor owned by someone else never shows up in another user's chain.
// The result is never nil.
func OwnedChainWorkSeries(n int, bySession map[int64][]WorkBucket, headOwner int64, members []int64) []int {
	if n < 0 {
		n = 0
	}
	out := make([]int, n)
	for _, id := range members {
		for _, w := range bySession[id] {
			if w.OwnerUserID != headOwner {
				continue
			}
			if w.Bucket >= 0 && w.Bucket < n {
				out[w.Bucket] += w.Seconds
			}
		}
	}
	return out
}

// OwnedChainContextSeries gives, for each of n buckets, the last prompt size measured
// by a session of the chain in it, nil when none was. The owner rule is that of
// OwnedChainWorkSeries. The result is never nil.
func OwnedChainContextSeries(n int, bySession map[int64][]WorkBucket, headOwner int64, members []int64) []*int64 {
	if n < 0 {
		n = 0
	}
	out := make([]*int64, n)
	at := make([]time.Time, n)
	for _, id := range members {
		for _, w := range bySession[id] {
			if w.OwnerUserID != headOwner || w.ContextTokens == nil || w.Bucket < 0 || w.Bucket >= n {
				continue
			}
			if out[w.Bucket] == nil || w.ContextAt.After(at[w.Bucket]) {
				out[w.Bucket], at[w.Bucket] = w.ContextTokens, w.ContextAt
			}
		}
	}
	return out
}

// FirstLauncherHead returns the current head of the first shown launcher of a
// chain, or 0 when none is shown. start holds the chain's lineage (the chain head
// first). The walk is breadth first: for each session it looks at its spawn parent,
// and when that parent's chain is not shown it keeps climbing, through the parent and
// through the parent's relaunch predecessors, so that a launcher that ended does not
// hide the launcher above it.
//
// spawnParent and precedent map a session id to its spawn parent and its relaunch
// predecessor (0 or absent when none); headOf maps a session id to the current head
// of its chain. shownHeads is the set of chain heads that may be returned: the
// open ones the viewer sees for a live launcher, all the seen ones otherwise. ownHead is the head of the chain being
// placed: a chain never launches itself.
func FirstLauncherHead(start []int64, spawnParent, precedent, headOf map[int64]int64, shownHeads map[int64]bool, ownHead int64) int64 {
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
			if h := headOf[p]; h > 0 && h != ownHead && shownHeads[h] {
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

// LineageRoot returns the oldest session of sid's relaunch lineage: the key under
// which every session of one chain is grouped, whichever of them is visible.
func LineageRoot(precedent map[int64]int64, sid int64) int64 {
	return lineageRoot(precedent, sid)
}
