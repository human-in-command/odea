package domain

import "time"

type SeatHold struct {
	ID              int64
	CrewID          int64
	Seat            SeatKey
	CountsFor       SeatKey
	LineageID       *int64
	SessionID       *int64
	ActionID        *int64
	StructureOrigin *StructureOrigin
	StartedAt       time.Time
	EndedAt         *time.Time
	End             SeatHoldEnd
}
