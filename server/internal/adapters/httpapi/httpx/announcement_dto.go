package httpx

import (
	"time"

	"odea/server/internal/domain"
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

// AnnouncementTeamJSON identifies the team owning an announcement.
type AnnouncementTeamJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// AnnouncementTakenBy is the taker of an announcement: either the full
// *AgentIdentityResponse or AnnouncementTakenBySession when the agent is unknown.
type AnnouncementTakenBy interface {
	isAnnouncementTakenBy()
}

// AnnouncementResponse is the announcement of a message: who took it, if
// anyone. taken_by is the taker's identity object, or only their session id
// when the agent is unknown; null while the announcement is open.
type AnnouncementResponse struct {
	Mine           bool                         `json:"mine"`
	State          domain.AnnouncementWireState `json:"state"`
	TakenAt        *string                      `json:"taken_at"`
	TakenBy        AnnouncementTakenBy          `json:"taken_by"`
	TakenByAgent   *int64                       `json:"taken_by_agent"`
	TakenBySession *int64                       `json:"taken_by_session"`
	Team           AnnouncementTeamJSON         `json:"team"`
	TeamID         int64                        `json:"team_id"`
}

// AnnouncementTakenBySession is taken_by when the taking agent could not be loaded.
type AnnouncementTakenBySession struct {
	SessionID *int64 `json:"session_id"`
}

func (AnnouncementTakenBySession) isAnnouncementTakenBy() {}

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
