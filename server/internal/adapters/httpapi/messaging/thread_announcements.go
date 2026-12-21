package messaging

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

func (h *Handler) BuildAnnouncementMap(ctx context.Context, actor domain.Actor, msgIDs []int64) map[int64]httpx.AnnouncementResponse {
	out := make(map[int64]httpx.AnnouncementResponse)
	if h.deps.Messaging == nil || len(msgIDs) == 0 {
		return out
	}
	rawRows, err := h.deps.Messaging.ListAnnouncementsForMessages(ctx, msgIDs)
	if err != nil {
		return out
	}

	agentIDs, sessIDs := announcementTakerIDs(rawRows)
	agentsMap, sessMap := h.reads().LookupAgentIdentities(ctx, actor.UserID, agentIDs, sessIDs)
	for _, r := range rawRows {
		out[r.MsgID] = httpx.AnnouncementToJSON(actor, httpx.AnnouncementRow(r), agentsMap, sessMap)
	}
	return out
}

// announcementTakerIDs lists the agents and sessions that hold an announcement.
func announcementTakerIDs(rows []messagingports.AnnouncementRow) (agentIDs, sessIDs []int64) {
	agentSet := make(map[int64]struct{})
	sessSet := make(map[int64]struct{})
	for _, r := range rows {
		if r.TakenByAgent != nil && *r.TakenByAgent > 0 {
			agentSet[*r.TakenByAgent] = struct{}{}
		}
		if r.TakenBySession != nil && *r.TakenBySession > 0 {
			sessSet[*r.TakenBySession] = struct{}{}
		}
	}
	return httpx.Int64Keys(agentSet), httpx.Int64Keys(sessSet)
}
