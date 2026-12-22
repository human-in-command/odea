package ui

import (
	"context"
	"log/slog"
	"time"

	"odea/server/internal/domain"
)

// overviewLauncherGraph is the launcher graph of the visible sessions, as the store
// reads it: relaunch predecessors, spawn parents and chain heads, by session id.
type overviewLauncherGraph struct {
	precedent map[int64]int64
	spawn     map[int64]int64
	headOf    map[int64]int64
}

// loadOverviewLauncherGraph reads the launcher graph of sids. A read failure is
// logged and leaves the overview without launchers and work predecessors, the same
// best-effort stance as the other overview reads.
func (h *Handler) loadOverviewLauncherGraph(ctx context.Context, sids []int64) overviewLauncherGraph {
	g := overviewLauncherGraph{
		precedent: make(map[int64]int64),
		spawn:     make(map[int64]int64),
		headOf:    make(map[int64]int64),
	}
	if h.deps.UI == nil || len(sids) == 0 {
		return g
	}
	nodes, err := h.deps.UI.ListOverviewLauncherNodes(ctx, sids)
	if err != nil {
		slog.Warn("overview launcher graph unavailable", "err", err)
		return g
	}
	for _, n := range nodes {
		g.headOf[n.SessionID] = n.ChainHeadID
		if n.RelaunchOf != nil && *n.RelaunchOf > 0 {
			g.precedent[n.SessionID] = *n.RelaunchOf
		}
		if n.SpawnParentID != nil && *n.SpawnParentID > 0 {
			g.spawn[n.SessionID] = *n.SpawnParentID
		}
	}
	return g
}

// overviewLauncherByHead returns, for each chain head of the window, the code of the
// current head of its first live launcher. Only heads the viewer sees and that are
// open can be a launcher, so no code leaves the visible list.
func overviewLauncherByHead(sList []overviewSessRow, fold domain.FoldResult, g overviewLauncherGraph, codeByID map[int64]string) map[int64]string {
	live := make(map[int64]bool)
	for _, sr := range sList {
		if fold.Head[sr.id] == sr.id && sr.endedAt == nil {
			live[sr.id] = true
		}
	}
	out := make(map[int64]string)
	for _, sr := range sList {
		if fold.Head[sr.id] != sr.id {
			continue
		}
		start := overviewChainLineage(sr.id, fold, g.precedent)
		if head := domain.FirstLiveLauncherHead(start, g.spawn, g.precedent, g.headOf, live, sr.id); head > 0 {
			out[sr.id] = codeByID[head]
		}
	}
	return out
}

// overviewChainLineage returns the chain of a head: the head, its folded visible
// members and every relaunch predecessor, each once, head first.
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

// overviewWorkSessions lists every session whose work a visible chain may sum: the
// visible sessions and all their relaunch predecessors, each once.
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

// loadOverviewSessionWork reads the half-hour working seconds of the chain sessions
// over the buckets-long grid that ends with the half hour of now. Each session maps
// to a series of exactly buckets values; a session without work has no entry.
func (h *Handler) loadOverviewSessionWork(ctx context.Context, sids []int64, precedent map[int64]int64, now time.Time, buckets int) map[int64][]int {
	series := make(map[int64][]int)
	if h.deps.UI == nil || len(sids) == 0 || buckets <= 0 {
		return series
	}
	rows, err := h.deps.UI.ListOverviewSessionWorkBuckets(ctx, overviewWorkSessions(sids, precedent), domain.OverviewWorkWindowStart(now, buckets), buckets)
	if err != nil {
		slog.Warn("overview session work unavailable", "err", err)
		return series
	}
	for _, row := range rows {
		if row.Bucket < 0 || row.Bucket >= buckets {
			continue
		}
		s := series[row.SessionID]
		if s == nil {
			s = make([]int, buckets)
			series[row.SessionID] = s
		}
		s[row.Bucket] += row.WorkingSeconds
	}
	return series
}

// overviewChainMembers maps each chain head of the window to the sessions whose work
// it sums: see overviewChainLineage.
func overviewChainMembers(sList []overviewSessRow, fold domain.FoldResult, precedent map[int64]int64) map[int64][]int64 {
	out := make(map[int64][]int64)
	for _, sr := range sList {
		if fold.Head[sr.id] == sr.id {
			out[sr.id] = overviewChainLineage(sr.id, fold, precedent)
		}
	}
	return out
}
