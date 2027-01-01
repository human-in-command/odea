package domain

import "time"

type AttentionRequest struct {
	MessageID  int64
	ThreadID   int64
	Seat       SeatKey
	At         time.Time
	StartedAt  *time.Time
	ETAMinutes *int
	WaitsOwner bool
}
