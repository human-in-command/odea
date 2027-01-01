package domain

func (plan StructurePlan) SeatsUnder(key SeatKey) []SeatKey {
	var under []SeatKey
	for _, seat := range plan.Seats {
		if plan.isAbove(key, seat.Key) {
			under = append(under, seat.Key)
		}
	}
	return under
}
