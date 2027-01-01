package domain

type SeatOccupancy struct {
	HoldID     int64
	SessionID  int64
	Lineage    int64
	Seat       SeatKey
	IsStopping bool
}

func (occupancy SeatOccupancy) CheckFreed(seat SeatKey) *Refusal {
	if occupancy.IsStopping {
		return SeatAlreadyStopping()
	}
	if occupancy.Seat != seat {
		return SeatNotHeldBySession()
	}
	return nil
}
