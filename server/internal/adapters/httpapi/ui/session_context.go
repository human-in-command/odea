package ui

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// LoadSessionSpaces derives, for each session, the SpaceSet of its project,
// read at request time (nothing is stored). The project is resolved like a thread
// participant's (`LoadProjectIndex`: link, remote through host and key aliases, presences,
// agent repository name); a merged project counts as its target. A session without a
// project of the user's stays unclassified, so the space filter never hides it. A failed
// read marks every requested session unreadable and is named in the returned parts.
func (h *Handler) LoadSessionSpaces(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
	out := make(map[int64]domain.SpaceSet, len(sessionIDs))
	if h.deps.UI == nil || userID <= 0 || len(sessionIDs) == 0 {
		return out, nil
	}
	unread := uiapp.NewUnreadParts(h.deps.Logger)
	idx, err := h.LoadProjectIndex(ctx, userID)
	if !unread.Read(ctx, apiv3.UnreadPartProjectIndex, err) {
		return httpx.UnreadableSpaces(sessionIDs), unread.List()
	}
	rows, err := h.deps.UI.ListSessionProjectRows(ctx, sessionIDs)
	if !unread.Read(ctx, apiv3.UnreadPartSessionProjects, err) {
		return httpx.UnreadableSpaces(sessionIDs), unread.List()
	}
	return resolveSessionSpacesFromRows(userID, idx, rows), unread.List()
}

// ToHTTPXSessionProjectRows converts UI port session project rows to shared httpx rows.
func ToHTTPXSessionProjectRows(rows []uiports.SessionProjectRow) []httpx.SessionProjectRow {
	out := make([]httpx.SessionProjectRow, len(rows))
	for i, r := range rows {
		out[i] = httpx.SessionProjectRow{
			SessionID:    r.SessionID,
			Input:        r.Input,
			MachineOwner: r.MachineOwner,
		}
	}
	return out
}

// resolveSessionSpacesFromRows resolves each session's SpaceSet using an
// already-loaded ProjectIndex and session project rows.
func resolveSessionSpacesFromRows(userID int64, idx *domain.ProjectIndex, rows []uiports.SessionProjectRow) map[int64]domain.SpaceSet {
	return httpx.ResolveSessionSpacesFromRows(userID, idx, ToHTTPXSessionProjectRows(rows))
}

// ThreadContextsFromApp converts uiapp thread contexts to shared httpx thread contexts.
func ThreadContextsFromApp(in map[int64]uiapp.ThreadContext) map[int64]httpx.ThreadContext {
	out := make(map[int64]httpx.ThreadContext, len(in))
	for tid, tc := range in {
		out[tid] = httpx.ThreadContext{
			Spaces:   tc.Spaces,
			Projects: tc.Projects,
			AwaitsMe: tc.AwaitsMe,
			MyWakeup: tc.MyWakeup,
			Unread:   tc.Unread,
		}
	}
	return out
}
