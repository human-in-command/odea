package session

import "time"

type PulseScheduledWakeupRow struct {
	ThreadID      int64
	ThreadSubject string
	Number        int
	Body          string
	CanReadBody   bool
	FirstFireAt   time.Time
	IntervalSec   *int
	Days          string
	EndsAt        *time.Time
	NextFireAt    *time.Time
	SetByAgentID  int64
	SetByName     string
	SetByMachine  string
	SetByType     string
	SetByOwnerID  int64
	SetByOwner    string
	Paused        bool
}
