package ui

import (
	"context"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) addOverviewCrews(ctx context.Context, actor domain.Actor, payload *OverviewResponse, unread *uiapp.UnreadParts) {
	if h.deps.UI == nil {
		return
	}
	threadIDs := make([]int64, 0, len(payload.Window.Threads))
	for _, thread := range payload.Window.Threads {
		threadIDs = append(threadIDs, thread.ID)
	}
	sessionIDs := make([]int64, 0, len(payload.Window.Sessions))
	ownedSessionIDs := make([]int64, 0, len(payload.Window.Sessions))
	for _, session := range payload.Window.Sessions {
		sessionIDs = append(sessionIDs, session.SessionID)
		if session.IsMine {
			ownedSessionIDs = append(ownedSessionIDs, session.SessionID)
		}
	}
	byThread, seatBySession, originsBySession, err := h.deps.UI.OverviewCrews(ctx, actor, threadIDs, sessionIDs, ownedSessionIDs)
	unread.Read(ctx, apiv3.UnreadPartStructureCrews, err)
	for index := range payload.Window.Threads {
		payload.Window.Threads[index].Crew = byThread[payload.Window.Threads[index].ID]
	}
	for index := range payload.Window.Sessions {
		sessionID := payload.Window.Sessions[index].SessionID
		payload.Window.Sessions[index].StructureSeat = seatBySession[sessionID]
		if payload.Window.Sessions[index].IsMine {
			payload.Window.Sessions[index].StructureOrigin = originsBySession[sessionID]
		}
	}
}
