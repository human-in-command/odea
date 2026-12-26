package ui

import (
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// foldOverviewSessions folds handoff chains across visible sessions and their launcher
// closure nodes, filling codeToHeadCode without extra SQL round-trips.
func foldOverviewSessions(sList []overviewSessRow, sids []int64, nodes []uiports.UIOverviewLauncherNode, codeToHeadCode map[string]string) (domain.FoldResult, map[int64]string) {
	precedent := make(map[int64]int64, len(sids)+len(nodes))
	codeByID := make(map[int64]string, len(sids)+len(nodes))
	for _, n := range nodes {
		if n.Code != "" {
			codeByID[n.SessionID] = n.Code
		}
		if n.RelaunchOf != nil && *n.RelaunchOf > 0 {
			precedent[n.SessionID] = *n.RelaunchOf
		}
	}
	for _, sr := range sList {
		if sr.code != "" {
			codeByID[sr.id] = sr.code
		}
		if sr.relaunchOf != nil && *sr.relaunchOf > 0 {
			precedent[sr.id] = *sr.relaunchOf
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
