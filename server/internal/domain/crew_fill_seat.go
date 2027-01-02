package domain

type CrewFillSeat struct {
	Seat     SeatKey
	Name     string
	Status   CrewFillStatus
	Reason   CrewFillReason
	ActionID int64
}
