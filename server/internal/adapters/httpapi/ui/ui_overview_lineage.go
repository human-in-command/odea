package ui

import (
	"context"

	"odea/server/internal/domain"
)

// loadOverviewSessionFolds loads the full relaunch_of lineage and folds the handoff chains,
// filling codeToHeadCode.
func (h *Handler) loadOverviewSessionFolds(ctx context.Context, sList []overviewSessRow, sids []int64, codeToHeadCode map[string]string) (domain.FoldResult, map[int64]string) {
	precedent := make(map[int64]int64, len(sids))
	codeByID := make(map[int64]string, len(sids))
	for _, sr := range sList {
		codeByID[sr.id] = sr.code
		if sr.relaunchOf != nil && *sr.relaunchOf > 0 {
			precedent[sr.id] = *sr.relaunchOf
		}
	}
	var missingAncIDs []int64
	seenMissing := make(map[int64]struct{})
	for _, sr := range sList {
		if sr.relaunchOf != nil && *sr.relaunchOf > 0 {
			pid := *sr.relaunchOf
			if _, inList := codeByID[pid]; !inList {
				if _, dup := seenMissing[pid]; !dup {
					seenMissing[pid] = struct{}{}
					missingAncIDs = append(missingAncIDs, pid)
				}
			}
		}
	}
	if h.deps.UI != nil && len(missingAncIDs) > 0 {
		if aRows, aErr := h.deps.UI.ListOverviewSessionAncestors(ctx, missingAncIDs); aErr == nil {
			for _, a := range aRows {
				codeByID[a.ID] = a.Code
				if a.RelaunchOf != nil && *a.RelaunchOf > 0 {
					precedent[a.ID] = *a.RelaunchOf
				}
			}
		}
	}
	fold := domain.FoldChains(precedent, sids)
	for _, sr := range sList {
		headID := fold.Head[sr.id]
		if headCode := codeByID[headID]; headCode != "" {
			codeToHeadCode[sr.code] = headCode
		}
	}
	return fold, codeByID
}
