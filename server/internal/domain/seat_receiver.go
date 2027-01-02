package domain

import "slices"

func (opener SeatedOpener) receiverFor(party PlanParty) (SeatedSession, bool) {
	plan := opener.Version.Plan
	for key, steps := opener.Seat, 0; key != "" && steps <= len(plan.Seats); steps++ {
		seat, known := plan.seat(key)
		if !known {
			return SeatedSession{}, false
		}
		if party != PlanPartyOutside || seat.isOpenToOutside() {
			others := slices.DeleteFunc(slices.Clone(opener.Seated[key]), func(session SeatedSession) bool { return session.SessionID == opener.SessionID })
			if receiver, held := leastBusy(others); held {
				return receiver, true
			}
		}
		key = seat.Above
	}
	return SeatedSession{}, false
}
