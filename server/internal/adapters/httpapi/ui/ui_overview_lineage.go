package ui

import (
	"context"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// loadOverviewSessionFolds loads the full relaunch_of lineage and folds the handoff chains,
// filling codeToHeadCode.
func (h *Handler) loadOverviewSessionFolds(ctx context.Context, sList []overviewSessRow, sids []int64, codeToHeadCode map[string]string) (domain.FoldResult, map[int64]string, map[int64]string) {
	precedent := make(map[int64]int64, len(sids))
	codeByID := make(map[int64]string, len(sids))
	for _, sr := range sList {
		codeByID[sr.id] = sr.code
		if sr.relaunchOf != nil && *sr.relaunchOf > 0 {
			precedent[sr.id] = *sr.relaunchOf
		}
	}
	var aRows []uiports.UIOverviewSessionAncestor
	if h.deps.UI != nil && len(sids) > 0 {
		if rows, aErr := h.deps.UI.ListOverviewSessionAncestors(ctx, sids); aErr == nil {
			aRows = rows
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
	launchers := overviewLauncherByHead(sList, aRows, precedent, fold, codeByID)
	return fold, codeByID, launchers
}
