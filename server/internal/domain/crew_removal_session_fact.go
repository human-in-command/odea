package domain

import "time"

type CrewRemovalSessionFact struct {
	SessionID       int64
	ActionID        int64
	Seat            SeatKey
	CountsFor       SeatKey
	Handle          string
	Role            string
	MachineName     string
	ConnectorSeenAt *time.Time
	SessionSeenAt   *time.Time
	IsAsleep        bool
	OpenRequests    int
	IsLaunched      bool
}
