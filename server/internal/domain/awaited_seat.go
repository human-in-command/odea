package domain

type AwaitedSeat struct {
	Seat     SeatKey
	Name     string
	Sessions StructureReadySessions
	Ready    int
	Expected int
}

func (seat AwaitedSeat) isReady() bool { return seat.Ready >= seat.Expected }
