package domain

import "time"

type SeatedSession struct {
	SessionID    int64
	AgentID      int64
	Address      string
	OpenRequests int
	Since        time.Time
	IsAway       bool
}

func (session SeatedSession) awayRank() int {
	if session.IsAway {
		return 1
	}
	return 0
}
