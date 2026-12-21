package httpx

import (
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// AnnouncementRow is an announcement read from storage with its current taker.
type AnnouncementRow struct {
	MsgID          int64
	TeamID         int64
	TeamName       string
	TakenByAgent   *int64
	TakenBySession *int64
	TakenAt        *time.Time
}

// AnnouncementTeamJSON aliases apiv3.AnnouncementTeam.
type AnnouncementTeamJSON = apiv3.AnnouncementTeam

// AnnouncementTakenBy aliases apiv3.AnnouncementTakenBy.
type AnnouncementTakenBy = apiv3.AnnouncementTakenBy

// AnnouncementResponse aliases apiv3.Announcement.
type AnnouncementResponse = apiv3.Announcement

// AnnouncementTakenBySession aliases apiv3.AnnouncementTakenBySession.
type AnnouncementTakenBySession = apiv3.AnnouncementTakenBySession

// AnnouncementToJSON renders an announcement for the viewer: open, or taken by
// an agent and whether that taker is the viewer.
func AnnouncementToJSON(actor domain.Actor, r AnnouncementRow, agentsMap map[int64]AgentIdentityRow, sessMap map[int64]SessionRuntimeRow) AnnouncementResponse {
	resp := AnnouncementResponse{
		State:          "open",
		TakenAt:        NullableTimeStr(r.TakenAt),
		TakenByAgent:   r.TakenByAgent,
		TakenBySession: r.TakenBySession,
		Team:           AnnouncementTeamJSON{ID: r.TeamID, Name: r.TeamName},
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
		resp.TakenBy = AnnouncementTakenBySession{SessionID: r.TakenBySession}
	}
	resp.Mine = announcementIsMine(actor, r, ident, known)
	return resp
}

// announcementTakerIdentity is the taker's identity object, carrying the
// session it took the announcement with.
func announcementTakerIdentity(actor domain.Actor, r AnnouncementRow, ident AgentIdentityRow, sessMap map[int64]SessionRuntimeRow) AnnouncementTakenBy {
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
	return AgentIdentityToJSONForViewer(ident, actor.UserID)
}

// announcementIsMine tells whether the viewer holds the announcement: the same
// session of the same agent, or their own human agent without a session.
func announcementIsMine(actor domain.Actor, r AnnouncementRow, ident AgentIdentityRow, known bool) bool {
	if actor.AgentID > 0 && *r.TakenByAgent == actor.AgentID &&
		((actor.SessionID == 0 && r.TakenBySession == nil) || (r.TakenBySession != nil && *r.TakenBySession == actor.SessionID)) {
		return true
	}
	return actor.UserID > 0 && r.TakenBySession == nil && known && ident.OwnerUserID == actor.UserID && domain.IsHumanAgentType(ident.AgentType)
}
