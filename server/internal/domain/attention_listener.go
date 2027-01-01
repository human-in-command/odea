package domain

import "time"

type AttentionListener struct {
	Party          PlanParty
	Seat           SeatKey
	At             time.Time
	WasThereBefore bool
}
