package ui

import (
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// overviewLauncherGraph is the launcher graph of the visible sessions, as the store
// reads it: relaunch predecessors and spawn parents, by session id.
type overviewLauncherGraph struct {
	precedent map[int64]int64
	spawn     map[int64]int64
}

func buildOverviewLauncherGraph(sList []overviewSessRow, nodes []uiports.UIOverviewLauncherNode) overviewLauncherGraph {
	g := overviewLauncherGraph{
		precedent: make(map[int64]int64, len(nodes)+len(sList)),
		spawn:     make(map[int64]int64, len(nodes)),
	}
	for _, sr := range sList {
		if sr.relaunchOf != nil && *sr.relaunchOf > 0 {
			g.precedent[sr.id] = *sr.relaunchOf
		}
	}
	for _, n := range nodes {
		if n.RelaunchOf != nil && *n.RelaunchOf > 0 {
			g.precedent[n.SessionID] = *n.RelaunchOf
		}
		if n.SpawnParentID != nil && *n.SpawnParentID > 0 {
			g.spawn[n.SessionID] = *n.SpawnParentID
		}
	}
	return g
}

// A session's current head is the visible head of its lineage root; a successor that never
// wrote is not visible, so it never stands in for the chain.
func overviewLauncherByHead(sList []overviewSessRow, fold domain.FoldResult, g overviewLauncherGraph, liveOnly bool) map[int64]int64 {
	shown := make(map[int64]bool)
	headByRoot := make(map[int64]int64)
	for _, sr := range sList {
		headByRoot[fold.Root[sr.id]] = fold.Head[sr.id]
		if fold.Head[sr.id] == sr.id && (!liveOnly || sr.endedAt == nil) {
			shown[sr.id] = true
		}
	}
	headOf := make(map[int64]int64)
	mapHead := func(id int64) {
		if _, done := headOf[id]; done || id <= 0 {
			return
		}
		if head := headByRoot[domain.LineageRoot(g.precedent, id)]; head > 0 {
			headOf[id] = head
		}
	}
	for id, prev := range g.precedent {
		mapHead(id)
		mapHead(prev)
	}
	for id, parent := range g.spawn {
		mapHead(id)
		mapHead(parent)
	}
	for _, sr := range sList {
		mapHead(sr.id)
	}

	out := make(map[int64]int64)
	for _, sr := range sList {
		if fold.Head[sr.id] != sr.id {
			continue
		}
		start := overviewChainLineage(sr.id, fold, g.precedent)
		if head := domain.FirstLauncherHead(start, g.spawn, g.precedent, headOf, shown, sr.id); head > 0 {
			out[sr.id] = head
		}
	}
	return out
}

func overviewChainLineage(head int64, fold domain.FoldResult, precedent map[int64]int64) []int64 {
	seen := make(map[int64]bool)
	var out []int64
	add := func(ids []int64) {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	add(domain.Lineage(precedent, head))
	add(fold.Folded[head])
	return out
}

func overviewChainMembers(sList []overviewSessRow, fold domain.FoldResult, precedent map[int64]int64) map[int64][]int64 {
	out := make(map[int64][]int64)
	for _, sr := range sList {
		if fold.Head[sr.id] == sr.id {
			out[sr.id] = overviewChainLineage(sr.id, fold, precedent)
		}
	}
	return out
}

func overviewWorkSessions(sids []int64, precedent map[int64]int64) []int64 {
	seen := make(map[int64]bool)
	var out []int64
	for _, sid := range sids {
		for _, id := range domain.Lineage(precedent, sid) {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

func buildOverviewSessionWorkMap(rows []uiports.UIOverviewSessionWorkBucket, buckets int) map[int64][]domain.WorkBucket {
	if len(rows) == 0 || buckets <= 0 {
		return nil
	}
	out := make(map[int64][]domain.WorkBucket)
	for _, row := range rows {
		if row.Bucket < 0 || row.Bucket >= buckets {
			continue
		}
		bucket := domain.WorkBucket{
			SessionID:     row.SessionID,
			OwnerUserID:   row.OwnerUserID,
			Bucket:        row.Bucket,
			Seconds:       row.WorkingSeconds,
			ContextTokens: row.ContextTokens,
		}
		if row.ContextAt != nil {
			bucket.ContextAt = *row.ContextAt
		}
		out[row.SessionID] = append(out[row.SessionID], bucket)
	}
	return out
}
