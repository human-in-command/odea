package connector

import (
	"fmt"
	"net/http"
	"time"
)

type endedSession struct {
	tool    string
	key     string
	session int64
}

type endedSessionRequest struct {
	Reason string `json:"reason"`
}

func (c *Connector) MarkSessionEnded(tool, key string, session int64) {
	if c.Secrets == nil || key == "" {
		return
	}
	if err := c.Secrets.MarkEnded(tool, key, session); err != nil {
		c.Journal(fmt.Sprintf("session secrets: ended session not recorded (%v)", err))
	}
}

func (c *Connector) closeEndedSessions(listed []ServedSession) []ServedSession {
	open := make([]ServedSession, 0, len(listed))
	for _, one := range listed {
		if !c.closeEndedSession(one) {
			open = append(open, one)
		}
	}
	return open
}

func (c *Connector) closeEndedSession(one ServedSession) bool {
	if c.Secrets == nil || one.SessionID <= 0 {
		return false
	}
	entry, ok, err := c.Secrets.ByKey(one.AgentType, derefString(one.SessionKey))
	if err != nil || !ok || !entry.Pending.Empty() || one.SessionID > entry.Ended {
		return false
	}
	_, err = c.CallRaw(http.MethodDelete, fmt.Sprintf("/api/v3/sessions/%d", one.SessionID),
		endedSessionRequest{Reason: "already ended on this machine"}, 5*time.Second, 0)
	if err != nil {
		c.Journal(fmt.Sprintf("session %d ended on this machine, not closed (%v)", one.SessionID, err))
		return false
	}
	c.Journal(fmt.Sprintf("session %d closed: it had already ended on this machine", one.SessionID))
	return true
}
