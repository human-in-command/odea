package domain

func (opener SeatedOpener) receiverFor(party PlanParty) (SeatedSession, bool) {
	plan := opener.Version.Plan
	for key, steps := opener.Seat, 0; key != "" && steps <= len(plan.Seats); steps++ {
		seat, known := plan.seat(key)
		if !known {
			return SeatedSession{}, false
		}
		if party != PlanPartyOutside || seat.isOpenToOutside() {
			if receiver, held := leastBusy(opener.Seated[key]); held {
				return receiver, true
			}
		}
		key = seat.Above
	}
	return SeatedSession{}, false
}
