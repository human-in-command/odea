package ui

import (
	"context"
	"log/slog"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// overviewLauncherByHead returns, for each chain head of the window, the current
// head code of the live chain that launched it (absent when none is alive).
// Candidates come from the spawn parents of the chain members and their relaunch
// lineage, in that order; the domain rule skips the chain itself and any chain
// whose head is not open, so a relaunched session never shows itself as launcher.
func overviewLauncherByHead(sList []overviewSessRow, ancestors []uiports.UIOverviewSessionAncestor, precedent map[int64]int64, fold domain.FoldResult, codeByID map[int64]string) map[int64]string {
	spawnByID := make(map[int64]string, len(sList))
	headOfCode := make(map[string]string, len(sList))
	openHeads := make(map[string]bool)
	for _, sr := range sList {
		if sr.spawnParentCode != nil {
			spawnByID[sr.id] = *sr.spawnParentCode
		}
		headOfCode[sr.code] = codeByID[fold.Head[sr.id]]
		if fold.Head[sr.id] == sr.id && sr.endedAt == nil {
			openHeads[sr.code] = true
		}
	}
	for _, a := range ancestors {
		if spawnByID[a.ID] == "" && a.SpawnParentCode != nil {
			spawnByID[a.ID] = *a.SpawnParentCode
		}
	}

	launchers := make(map[int64]string)
	for _, sr := range sList {
		if fold.Head[sr.id] != sr.id {
			continue
		}
		members := append([]int64{sr.id}, fold.Folded[sr.id]...)
		var lineage []int64
		for _, m := range members {
			lineage = append(lineage, domain.Lineage(precedent, m)...)
		}
		spawnCodes := domain.LauncherCandidates(lineage, spawnByID)
		heads := make([]string, 0, len(spawnCodes))
		for _, code := range spawnCodes {
			if head, ok := headOfCode[code]; ok {
				heads = append(heads, head)
			} else {
				heads = append(heads, code)
			}
		}
		if code := domain.LiveLauncherCode([]string{sr.code}, heads, openHeads); code != "" {
			launchers[sr.id] = code
		}
	}
	return launchers
}

// loadOverviewSessionWork reads the half-hour working seconds of the visible sessions
// over the buckets-long grid that ends with the half hour of now. Each session maps
// to a series of exactly buckets values; a session without work has no entry.
func (h *Handler) loadOverviewSessionWork(ctx context.Context, sids []int64, now time.Time, buckets int) map[int64][]int {
	series := make(map[int64][]int)
	if h.deps.UI == nil || len(sids) == 0 || buckets <= 0 {
		return series
	}
	rows, err := h.deps.UI.ListOverviewSessionWorkBuckets(ctx, sids, domain.OverviewWorkWindowStart(now, buckets), buckets)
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
