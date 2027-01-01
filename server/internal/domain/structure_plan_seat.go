package domain

func (plan StructurePlan) SeatOf(key SeatKey) (Seat, bool) {
	for _, seat := range plan.Seats {
		if seat.Key == key {
			return seat, true
		}
	}
	return Seat{}, false
}

func (count PlanCount) HasRoom(taken int) bool { return count.Unlimited || taken < count.AtMost }
