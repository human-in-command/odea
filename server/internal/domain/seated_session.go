package domain

import "time"

type SeatedSession struct {
	SessionID    int64
	AgentID      int64
	Address      string
	OpenRequests int
	Since        time.Time
	IsAway       bool
	IsStopping   bool
}
