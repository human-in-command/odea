package httpapi

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// loadSessionSpaces derives, for each session, the SpaceSet of its project,
// read at request time (nothing is stored). The project is resolved like a thread
// participant's (`loadProjectIndex`: link, remote through host and key aliases, presences,
// agent repository name); a merged project counts as its target. A session without a
// project of the user's stays unclassified, so the space filter never hides it.
func (rt *Router) loadSessionSpaces(ctx context.Context, userID int64, sessionIDs []int64) map[int64]domain.SpaceSet {
	out := make(map[int64]domain.SpaceSet, len(sessionIDs))
	if rt.deps.UI == nil || userID <= 0 || len(sessionIDs) == 0 {
		return out
	}
	idx := rt.loadProjectIndex(ctx, userID)
	rows, err := rt.deps.UI.ListSessionProjectRows(ctx, sessionIDs)
	if err != nil {
		return out
	}
	return resolveSessionSpacesFromRows(userID, idx, rows)
}

// resolveSessionSpacesFromRows resolves each session's SpaceSet using an
// already-loaded ProjectIndex and session project rows.
func resolveSessionSpacesFromRows(userID int64, idx *domain.ProjectIndex, rows []ports.SessionProjectRow) map[int64]domain.SpaceSet {
	out := make(map[int64]domain.SpaceSet, len(rows))
	for _, row := range rows {
		sp := sessionProjectRow{in: row.Input, machineOwner: row.MachineOwner}
		if p, ok := sp.resolve(userID, idx); ok {
			out[row.SessionID] = domain.SpaceSet{
				Keys:      domain.UnionSpaceKeys([][]string{p.Spaces}),
				AllSpaces: p.AllSpaces,
			}
		}
	}
	return out
}

func threadContextsFromApp(in map[int64]app.ThreadContext) map[int64]httpx.ThreadContext {
	out := make(map[int64]httpx.ThreadContext, len(in))
	for tid, tc := range in {
		out[tid] = httpx.ThreadContext{
			Spaces:   tc.Spaces,
			Projects: tc.Projects,
			AwaitsMe: tc.AwaitsMe,
			MyWakeup: tc.MyWakeup,
		}
	}
	return out
}
