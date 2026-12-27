package contract

import "time"

type OutOfCreditEvent struct {
	Provider  string
	Tool      string
	Scope     string
	Window    string
	SessionID int64
	ResumesAt time.Time
	Detail    string
}
