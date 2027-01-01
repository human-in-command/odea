package domain

type SeatSessionEnd string

const (
	SeatSessionEndsWhenStopped   SeatSessionEnd = "when_stopped"
	SeatSessionEndsWhenDelivered SeatSessionEnd = "when_delivered"
)

func AllSeatSessionEnds() []SeatSessionEnd {
	return []SeatSessionEnd{SeatSessionEndsWhenStopped, SeatSessionEndsWhenDelivered}
}

func (value SeatSessionEnd) Valid() bool { return inList(value, AllSeatSessionEnds()) }
