package contract

import "time"

type OutOfCreditEvent struct {
	Provider      string
	ToolAccountID int64
	Tool          string
	Scope         string
	Window        string
	SessionID     int64
	ResumesAt     time.Time
	Detail        string
}
