package httpapi

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// announcementTakenBy is the taker of an announcement: either the full
// *agentIdentityResponse or announcementTakenBySession when the agent is unknown.
type announcementTakenBy interface {
	isAnnouncementTakenBy()
}

// announcementResponse is the announcement of a message: who took it, if
// anyone. taken_by is the taker's identity object, or only their session id
// when the agent is unknown; null while the announcement is open.
type announcementResponse struct {
	Mine           bool                         `json:"mine"`
	State          domain.AnnouncementWireState `json:"state"`
	TakenAt        *string                      `json:"taken_at"`
	TakenBy        announcementTakenBy          `json:"taken_by"`
	TakenByAgent   *int64                       `json:"taken_by_agent"`
	TakenBySession *int64                       `json:"taken_by_session"`
	Team           announcementTeamJSON         `json:"team"`
	TeamID         int64                        `json:"team_id"`
}

// announcementTakenBySession is taken_by when the taking agent could not be loaded.
type announcementTakenBySession struct {
	SessionID *int64 `json:"session_id"`
}

func (announcementTakenBySession) isAnnouncementTakenBy() {}

func (rt *Router) buildAnnouncementMap(ctx context.Context, actor domain.Actor, msgIDs []int64) map[int64]announcementResponse {
	out := make(map[int64]announcementResponse)
	if rt.deps.Messaging == nil || len(msgIDs) == 0 {
		return out
	}
	rawRows, err := rt.deps.Messaging.ListAnnouncementsForMessages(ctx, msgIDs)
	if err != nil {
		return out
	}

	agentIDs, sessIDs := announcementTakerIDs(rawRows)
	agentsMap, sessMap := rt.reads().LookupAgentIdentities(ctx, actor.UserID, agentIDs, sessIDs)
	for _, r := range rawRows {
		out[r.MsgID] = announcementToJSON(actor, r, agentsMap, sessMap)
	}
	return out
}

// announcementTakerIDs lists the agents and sessions that hold an announcement.
func announcementTakerIDs(rows []ports.AnnouncementRow) (agentIDs, sessIDs []int64) {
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
	return int64Keys(agentSet), int64Keys(sessSet)
}

// announcementToJSON renders an announcement for the viewer: open, or taken by
// an agent and whether that taker is the viewer.
func announcementToJSON(actor domain.Actor, r ports.AnnouncementRow, agentsMap map[int64]httpx.AgentIdentityRow, sessMap map[int64]httpx.SessionRuntimeRow) announcementResponse {
	resp := announcementResponse{
		State:          "open",
		TakenAt:        httpx.NullableTimeStr(r.TakenAt),
		TakenByAgent:   r.TakenByAgent,
		TakenBySession: r.TakenBySession,
		Team:           announcementTeamJSON{ID: r.TeamID, Name: r.TeamName},
		TeamID:         r.TeamID,
	}
	if r.TakenByAgent == nil {
		return resp
	}
	resp.State = "taken"
	ident, known := agentsMap[*r.TakenByAgent]
	if known {
		resp.TakenBy = announcementTakerIdentity(actor, r, ident, sessMap)
	} else {
		resp.TakenBy = announcementTakenBySession{SessionID: r.TakenBySession}
	}
	resp.Mine = announcementIsMine(actor, r, ident, known)
	return resp
}

// announcementTakerIdentity is the taker's identity object, carrying the
// session it took the announcement with.
func announcementTakerIdentity(actor domain.Actor, r ports.AnnouncementRow, ident httpx.AgentIdentityRow, sessMap map[int64]httpx.SessionRuntimeRow) announcementTakenBy {
	if r.TakenBySession != nil {
		ident.SessionID = r.TakenBySession
		if sr, ok := sessMap[*r.TakenBySession]; ok {
			if sr.Code != "" {
				c := sr.Code
				ident.SessionCode = &c
			}
			if sr.Role != "" {
				rl := sr.Role
				ident.SessionRole = &rl
			}
		}
	}
	return agentIdentityToJSONForViewer(ident, actor.UserID)
}

// announcementIsMine tells whether the viewer holds the announcement: the same
// session of the same agent, or their own human agent without a session.
func announcementIsMine(actor domain.Actor, r ports.AnnouncementRow, ident httpx.AgentIdentityRow, known bool) bool {
	if actor.AgentID > 0 && *r.TakenByAgent == actor.AgentID &&
		((actor.SessionID == 0 && r.TakenBySession == nil) || (r.TakenBySession != nil && *r.TakenBySession == actor.SessionID)) {
		return true
	}
	return actor.UserID > 0 && r.TakenBySession == nil && known && ident.OwnerUserID == actor.UserID && domain.IsHumanAgentType(ident.AgentType)
}
