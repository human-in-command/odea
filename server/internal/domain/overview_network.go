package domain

import "time"

const OverviewWorkBucketMin = 30

// Whatever the window, the work series of one chain stops at 24 hours: longer periods belong to activity/history.
const OverviewWorkMaxBuckets = 48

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

func OverviewWorkWindowStart(now time.Time, buckets int) time.Time {
	step := OverviewWorkBucketMin * time.Minute
	last := now.UTC().Truncate(step)
	if buckets < 1 {
		buckets = 1
	}
	return last.Add(-time.Duration(buckets-1) * step)
}

type WorkBucket struct {
	SessionID     int64
	OwnerUserID   int64
	Bucket        int
	Seconds       int
	ContextTokens *int64
	ContextAt     time.Time
}

// Only the work of sessions owned by the chain head's owner counts: a relaunch predecessor owned by someone else
// never shows up in another user's chain. The result is never nil.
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

// The owner rule is that of OwnedChainWorkSeries. The result is never nil.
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

// So that a launcher that ended does not hide the launcher above it, the walk keeps climbing
// through the parent and its relaunch predecessors when that parent's chain is not shown.
// A chain never launches itself.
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

// The key under which every session of one chain is grouped, whichever of them is visible.
func LineageRoot(precedent map[int64]int64, sid int64) int64 {
	return lineageRoot(precedent, sid)
}
