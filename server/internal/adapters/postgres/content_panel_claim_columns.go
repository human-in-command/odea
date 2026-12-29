package postgres

import (
	"time"

	"odea/server/internal/domain"
)

type panelClaimColumns struct {
	sessionID, agentID                         *int64
	since, announcedAt, endedAt                *time.Time
	name, machine, agentType, repo, code, role *string
}

func (c panelClaimColumns) claim() domain.PanelClaim {
	out := domain.PanelClaim{SessionID: c.sessionID, Since: c.since, AnnouncedAt: c.announcedAt, SessionEnded: c.endedAt != nil}
	if c.sessionID == nil {
		return out
	}
	text := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	out.Writer = domain.ActorIdentity{
		Name: text(c.name), Machine: text(c.machine), AgentType: text(c.agentType), Repo: text(c.repo),
		SessionCode: text(c.code), SessionRole: text(c.role),
	}
	if c.agentID != nil {
		out.Writer.AgentID = *c.agentID
	}
	return out
}
