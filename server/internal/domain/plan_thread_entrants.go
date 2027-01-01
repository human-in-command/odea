package domain

import "slices"

type PlanThreadEntrants struct {
	Seats []SeatKey
	Owner bool
}

func (plan StructurePlan) EntrantsSince(former StructurePlan, key PlanThreadKey) PlanThreadEntrants {
	before, after := findPlanThread(former.Threads, key), findPlanThread(plan.Threads, key)
	entrants := PlanThreadEntrants{Owner: after.HasOwnerPresent() && !before.HasOwnerPresent()}
	for _, seat := range after.presentSeats() {
		if !slices.Contains(before.presentSeats(), seat) {
			entrants.Seats = append(entrants.Seats, seat)
		}
	}
	return entrants
}
