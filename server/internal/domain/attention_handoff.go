package domain

import "time"

type AttentionHandoff struct {
	HandoffID int64
	Seat      SeatKey
	Since     time.Time
	ThreadID  int64
	Cause     HandoffWaitCause
}
