package domain

type SeatHoldEnd string

const (
	SeatHoldSessionEnded     SeatHoldEnd = "session_ended"
	SeatHoldHandoffAbandoned SeatHoldEnd = "handoff_abandoned"
	SeatHoldFreedByOwner     SeatHoldEnd = "freed_by_owner"
	SeatHoldSeatRemoved      SeatHoldEnd = "seat_removed"
)

func AllSeatHoldEnds() []SeatHoldEnd {
	return []SeatHoldEnd{SeatHoldSessionEnded, SeatHoldHandoffAbandoned, SeatHoldFreedByOwner, SeatHoldSeatRemoved}
}

func (value SeatHoldEnd) Valid() bool { return inList(value, AllSeatHoldEnds()) }
